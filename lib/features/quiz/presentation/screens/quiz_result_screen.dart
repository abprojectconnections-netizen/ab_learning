// lib/features/quiz/presentation/screens/quiz_result_screen.dart
import 'package:flutter/material.dart';
import '../../../../core/theme/app_colors.dart';
import '../../../../core/widgets/app_button.dart';
import '../../../../core/widgets/empty_state.dart';
import '../../../../core/widgets/app_page.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../providers/quiz_providers.dart';
import '../../../../core/router/route_paths.dart';

class QuizResultScreen extends ConsumerWidget {
  final String courseId;
  final String quizId;
  const QuizResultScreen({super.key, required this.courseId, required this.quizId});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final result = ref.watch(lastQuizResultProvider);
    if (result == null) {
      return const AppPage(title: 'ผลคะแนน', body: AppEmptyState(message: 'ไม่พบผลคะแนน กรุณาทำแบบทดสอบใหม่'));
    }
    return AppPage(
      title: 'ผลคะแนน',
      padBody: false,
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(result.passed ? Icons.check_circle : Icons.cancel, size: 64, color: result.passed ? AppColors.success : AppColors.danger),
            const SizedBox(height: 12),
            Text('${result.scorePercent}%', style: Theme.of(context).textTheme.headlineMedium),
            Text(result.passed ? 'ผ่านเกณฑ์' : 'ไม่ผ่านเกณฑ์ ลองใหม่อีกครั้ง'),
            if (result.certificateIssued)
              const Padding(
                padding: EdgeInsets.only(top: 8),
                child: Text('คุณได้รับใบประกาศนียบัตรแล้ว'),
              ),
            const SizedBox(height: 24),
            AppButton(
              label: 'กลับไปเรียนต่อ',
              icon: Icons.play_arrow_rounded,
              onPressed: () {
                final lectureId = ref.read(quizByIdProvider(quizId)).valueOrNull?.lectureId;
                context.go(lectureId == null || lectureId.isEmpty
                    ? RoutePaths.courseDetail.replaceFirst(':courseId', courseId)
                    : RoutePaths.videoLearning
                        .replaceFirst(':courseId', courseId)
                        .replaceFirst(':lectureId', lectureId));
              },
            ),
          ],
        ),
      ),
    );
  }
}