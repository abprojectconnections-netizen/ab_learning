import 'package:ab_learning/features/notification/data/notification_repository.dart';
import 'package:ab_learning/features/notification/domain/notification_model.dart';
import 'package:ab_learning/features/notification/presentation/providers/notification_provider.dart';
import 'package:ab_learning/features/notification/presentation/screens/notification_screen.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

class _FakeNotifications implements NotificationRepository {
  _FakeNotifications(this.items);
  List<NotificationItem> items;
  final read = <String>[];
  var allRead = 0;

  @override
  Stream<List<NotificationItem>> watchMine() => Stream.value(items);
  @override
  Future<void> markRead(String id) async => read.add(id);
  @override
  Future<void> markAllRead() async => allRead++;
}

NotificationItem _n(String id, String title, {bool read = false}) =>
    NotificationItem(
        id: id,
        title: title,
        message: 'body $id',
        timestamp: DateTime(2026, 12, 15, 9, 5),
        isRead: read);

Future<void> _pump(WidgetTester tester, _FakeNotifications repo) =>
    tester.pumpWidget(ProviderScope(
      overrides: [
        notificationRepositoryProvider.overrideWithValue(repo),
        notificationProvider.overrideWith((ref) => repo.watchMine()),
      ],
      child: const MaterialApp(home: NotificationScreen()),
    ));

void main() {
  testWidgets('lists notifications, marks one and all as read', (tester) async {
    final repo = _FakeNotifications(
        [_n('7', 'ชำระเงินสำเร็จ'), _n('6', 'คืนเงินแล้ว', read: true)]);
    await _pump(tester, repo);
    await tester.pumpAndSettle();

    expect(find.text('ชำระเงินสำเร็จ'), findsOneWidget);
    expect(find.text('body 6'), findsOneWidget);

    await tester.tap(find.text('ชำระเงินสำเร็จ'));
    expect(repo.read, ['7']);
    await tester.tap(find.text('คืนเงินแล้ว')); // already read: no call
    expect(repo.read, ['7']);

    await tester.tap(find.text('อ่านทั้งหมดแล้ว'));
    await tester.pump();
    expect(repo.allRead, 1);
  });

  testWidgets('no unread: no mark-all button', (tester) async {
    await _pump(tester, _FakeNotifications([_n('1', 'x', read: true)]));
    await tester.pumpAndSettle();
    expect(find.text('อ่านทั้งหมดแล้ว'), findsNothing);
  });

  testWidgets('empty list message', (tester) async {
    await _pump(tester, _FakeNotifications([]));
    await tester.pumpAndSettle();
    expect(find.text('ยังไม่มีการแจ้งเตือนในขณะนี้'), findsOneWidget);
  });
}
