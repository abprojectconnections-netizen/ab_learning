// lib/features/quiz/presentation/providers/quiz_providers.dart
import 'package:cloud_firestore/cloud_firestore.dart';
import 'package:cloud_functions/cloud_functions.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../../core/functions/cloud_callables.dart';
import '../../../../core/config/api_config.dart';
import '../../../../core/network/api_providers.dart';
import '../../data/quiz_repository.dart';
import '../../data/rest_quiz_repository.dart';
import '../../domain/quiz_model.dart';

/// Go + MySQL API when API_BASE_URL is defined, Firebase otherwise.
final quizRepositoryProvider = Provider<QuizRepository>((ref) {
  if (ref.watch(useRestBackendProvider)) {
    return RestQuizRepository(ref.watch(apiClientProvider));
  }
  return FirebaseQuizRepository(
    firestore: FirebaseFirestore.instance,
    functions: FirebaseFunctions.instance,
    callables: ref.watch(cloudCallablesProvider),
  );
});

final quizByIdProvider = FutureProvider.autoDispose.family<QuizModel, String>((ref, quizId) {
  return ref.watch(quizRepositoryProvider).getQuiz(quizId);
});

final courseQuizProvider = FutureProvider.autoDispose.family<QuizModel?, String>((ref, courseId) {
  return ref.watch(quizRepositoryProvider).getQuizForCourse(courseId);
});

final lastQuizResultProvider = StateProvider<QuizResult?>((ref) => null);
