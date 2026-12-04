// lib/core/widgets/mock_mode_banner.dart
import 'package:flutter/material.dart';

import '../config/api_config.dart';

/// Shown on screens that run without Cloud Functions
/// (--dart-define=MOCK_CLOUD_FUNCTIONS=true). Renders nothing otherwise.
class MockModeBanner extends StatelessWidget {
  const MockModeBanner({super.key, this.enabled = kMockCloudFunctions});

  final bool enabled;

  @override
  Widget build(BuildContext context) {
    if (!enabled) return const SizedBox.shrink();
    return Container(
      width: double.infinity,
      color: const Color(0xFFFFF4E5),
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
      child: const Row(
        children: [
          Icon(Icons.science_outlined, size: 18, color: Color(0xFF8A4B00)),
          SizedBox(width: 8),
          Expanded(
            child: Text(
              'โหมดจำลอง (ยังไม่ได้เปิด Cloud Functions): ข้อมูลที่แสดงมาจากฐานข้อมูลจริง '
              'แต่การทำรายการฝั่งเซิร์ฟเวอร์ เช่น ถอนเงิน ชำระเงิน ตรวจข้อสอบ ออกใบประกาศ '
              'และจัดการผู้ใช้ เป็นการจำลอง ไม่ได้บันทึกจริง',
              style: TextStyle(color: Color(0xFF8A4B00), fontSize: 13),
            ),
          ),
        ],
      ),
    );
  }
}
