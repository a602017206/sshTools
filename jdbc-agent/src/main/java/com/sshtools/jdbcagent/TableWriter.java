package com.sshtools.jdbcagent;

import com.sshtools.jdbcagent.proto.ApplyTableChangesRequest;
import com.sshtools.jdbcagent.proto.Row;
import com.sshtools.jdbcagent.proto.TableChange;
import io.grpc.Context;

import java.sql.Connection;
import java.sql.PreparedStatement;
import java.sql.SQLException;
import java.sql.Types;
import java.util.HashSet;

final class TableWriter {
    private TableWriter() {}

    static int apply(Connection connection, ApplyTableChangesRequest request) throws SQLException {
        if (!connection.getAutoCommit()) throw new SQLException("连接已有事务，请先提交或回滚");
        if (request.getChangesCount() == 0) throw new SQLException("没有待执行的记录");
        connection.setAutoCommit(false);
        int sourceRow = 0;
        boolean committed = false;
        try {
            int i = 0;
            while (i < request.getChangesCount()) {
                TableChange first = request.getChanges(i);
                sourceRow = first.getSourceRow();
                try (PreparedStatement statement = connection.prepareStatement(first.getSql())) {
                    do {
                        TableChange change = request.getChanges(i++);
                        sourceRow = change.getSourceRow();
                        checkCancellation();
                        bind(statement, change.getParameters(), request.getPostgres());
                        if (statement.executeUpdate() != 1) {
                            throw new SQLException("目标记录已变更或受影响的行数不是 1，请重新比对");
                        }
                    } while (i < request.getChangesCount() && first.getSql().equals(request.getChanges(i).getSql()));
                }
            }
            checkCancellation();
            connection.commit();
            committed = true;
            return i;
        } catch (Exception failure) {
            try {
                connection.rollback();
            } catch (SQLException rollbackError) {
                failure.addSuppressed(rollbackError);
                connection.close();
                throw new SQLException("回滚失败，请核对目标表后重新连接", failure);
            }
            throw new SQLException("源数据第 " + sourceRow + " 行写入失败，已请求回滚。" + failure.getMessage(), failure);
        } finally {
            if (!connection.isClosed()) {
                try {
                    connection.setAutoCommit(true);
                } catch (SQLException resetError) {
                    connection.close();
                    throw new SQLException(committed ? "数据已提交，连接重置失败，请勿重复提交" : "连接重置失败，请核对目标表", resetError);
                }
            }
        }
    }

    private static void checkCancellation() throws SQLException {
        if (Context.current().isCancelled()) throw new SQLException("任务已取消");
    }

    private static void bind(PreparedStatement statement, Row row, boolean postgres) throws SQLException {
        var nulls = new HashSet<>(row.getNullIndicesList());
        for (int i = 0; i < row.getValuesCount(); i++) {
            if (nulls.contains(i)) statement.setObject(i + 1, null);
            else if (postgres) statement.setObject(i + 1, row.getValues(i), Types.OTHER);
            else statement.setString(i + 1, row.getValues(i));
        }
    }
}
