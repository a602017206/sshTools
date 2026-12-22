package com.sshtools.jdbcagent;

import com.sshtools.jdbcagent.proto.ApplyTableChangesRequest;
import com.sshtools.jdbcagent.proto.ExecuteQueryRequest;
import com.sshtools.jdbcagent.proto.OpenSessionRequest;
import com.sshtools.jdbcagent.proto.OpenSessionResponse;
import com.sshtools.jdbcagent.proto.QueryResult;
import com.sshtools.jdbcagent.proto.Row;
import io.grpc.Status;
import io.grpc.stub.StreamObserver;

import java.sql.Connection;
import java.sql.Driver;
import java.sql.ResultSet;
import java.sql.ResultSetMetaData;
import java.sql.Statement;
import java.util.HexFormat;
import java.util.Properties;

public class QueryServiceImpl extends HealthServiceImpl {
    private final ConnectionRegistry registry;
    private final DriverLoader driverLoader;

    public QueryServiceImpl(String token, ConnectionRegistry registry, DriverLoader driverLoader) {
        super(token);
        this.registry = registry;
        this.driverLoader = driverLoader;
    }

    @Override
    public void openSession(OpenSessionRequest request, StreamObserver<OpenSessionResponse> responseObserver) {
        if (!isAuthorized(request.getToken(), responseObserver)) {
            return;
        }

        try {
            Driver driver = driverLoader.load(request.getProfile());
            Properties properties = new Properties();
            properties.putAll(request.getPropertiesMap());
            if (!request.getUser().isBlank()) {
                properties.setProperty("user", request.getUser());
            }
            if (!request.getPassword().isBlank()) {
                properties.setProperty("password", request.getPassword());
            }

            String url = renderUrl(request);
            Connection connection = driver.connect(url, properties);
            if (connection == null) {
                responseObserver.onError(Status.INVALID_ARGUMENT
                        .withDescription("driver rejected url")
                        .asRuntimeException());
                return;
            }

            registry.put(request.getSessionId(), connection);
            responseObserver.onNext(OpenSessionResponse.newBuilder()
                    .setSessionId(request.getSessionId())
                    .build());
            responseObserver.onCompleted();
        } catch (Exception e) {
            responseObserver.onError(Status.INTERNAL
                    .withDescription(e.getMessage())
                    .withCause(e)
                    .asRuntimeException());
        }
    }

    @Override
    public void executeQuery(ExecuteQueryRequest request, StreamObserver<QueryResult> responseObserver) {
        if (!isAuthorized(request.getToken(), responseObserver)) {
            return;
        }

        try {
            QueryResult result = registry.withConnection(request.getSessionId(), connection -> {
                try (Statement statement = connection.createStatement()) {
                    boolean hasResultSet = statement.execute(request.getSql());
                    QueryResult.Builder builder = QueryResult.newBuilder();
                    if (hasResultSet) {
                        appendRows(statement.getResultSet(), builder);
                    } else {
                        builder.setAffected(statement.getUpdateCount());
                    }
                    return builder.build();
                }
            });
            responseObserver.onNext(result);
            responseObserver.onCompleted();
        } catch (Exception e) {
            responseObserver.onError(Status.fromThrowable(e)
                    .withDescription(e.getMessage())
                    .withCause(e)
                    .asRuntimeException());
        }
    }

    @Override
    public void applyTableChanges(ApplyTableChangesRequest request, StreamObserver<QueryResult> observer) {
        if (!isAuthorized(request.getToken(), observer)) return;
        try {
            int count = registry.withConnection(request.getSessionId(),
                    connection -> TableWriter.apply(connection, request));
            observer.onNext(QueryResult.newBuilder().setAffected(count).build());
            observer.onCompleted();
        } catch (Exception error) {
            observer.onError(Status.ABORTED.withDescription(error.getMessage()).withCause(error).asRuntimeException());
        }
    }

    private static void appendRows(ResultSet resultSet, QueryResult.Builder result) throws Exception {
        ResultSetMetaData metaData = resultSet.getMetaData();
        int columnCount = metaData.getColumnCount();
        for (int i = 1; i <= columnCount; i++) {
            result.addColumns(metaData.getColumnLabel(i));
        }

        while (resultSet.next()) {
            Row.Builder row = Row.newBuilder();
            for (int i = 1; i <= columnCount; i++) {
                Object value = resultSet.getObject(i);
                if (value == null) {
                    row.addNullIndices(i - 1);
                }
                if (value instanceof byte[] bytes) {
                    row.addValues("0x" + HexFormat.of().formatHex(bytes));
                } else if (value instanceof java.sql.Blob || value instanceof java.sql.Clob) {
                    // JDBC 大对象句柄的 toString 不是字段内容。
                    if (value instanceof java.sql.Blob) {
                        row.addValues("0x" + HexFormat.of().formatHex(resultSet.getBytes(i)));
                    } else {
                        row.addValues(resultSet.getString(i));
                    }
                } else {
                    row.addValues(value == null ? "" : String.valueOf(value));
                }
            }
            result.addRows(row);
        }
    }

    private static String renderUrl(OpenSessionRequest request) {
        return request.getProfile().getUrlTemplate()
                .replace("{host}", request.getHost())
                .replace("{port}", Integer.toString(request.getPort()))
                .replace("{database}", request.getDatabase());
    }
}
