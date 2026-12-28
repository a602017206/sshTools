import 'package:ahasshtools_flutter/data/models/connection_model.dart';
import 'package:ahasshtools_flutter/data/repositories/connection_repository.dart';
import 'package:ahasshtools_flutter/data/repositories/session_repository.dart';
import 'package:ahasshtools_flutter/main.dart';
import 'package:ahasshtools_flutter/presentation/providers/api_providers.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

// 导航测试只返回空资产和会话列表，禁止访问开发机上的服务。
class _Connections extends Fake implements ConnectionRepository {
  @override
  Future<List<ConnectionModel>> getConnections() async => [];
}

class _Sessions extends Fake implements SessionRepository {
  int loads = 0;
  @override
  Future<List<String>> listSessions() async {
    loads++;
    return [];
  }
}

void main() {
  for (final width in [390.0, 800.0]) {
    testWidgets('宽度 $width 下依次打开五个页面，重返会话时重新读取列表', (tester) async {
      SharedPreferences.setMockInitialValues({});
      await tester.binding.setSurfaceSize(Size(width, 820));
      addTearDown(() => tester.binding.setSurfaceSize(null));
      final sessions = _Sessions();
      await tester.pumpWidget(ProviderScope(
        overrides: [
          connectionRepositoryProvider.overrideWithValue(_Connections()),
          sessionRepositoryProvider.overrideWithValue(sessions),
        ],
        child: const SSHToolsApp(),
      ));
      await tester.pumpAndSettle();
      final nav = find.byType(NavigationBar);
      final tabs = ['仪表盘', '资产列表', '终端', '会话列表', '设置'];
      expect(tester.widget<NavigationBar>(nav).selectedIndex, 0);
      for (final index in [1, 2, 3, 4, 0, 3]) {
        await tester
            .tap(find.descendant(of: nav, matching: find.text(tabs[index])));
        await tester.pumpAndSettle();
        expect(tester.widget<NavigationBar>(nav).selectedIndex, index);
        expect(tester.takeException(), isNull);
      }
      expect(sessions.loads, 3);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
}
