// lib/features/discussion/presentation/providers/discussion_providers.dart
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../core/network/api_providers.dart';
import '../../data/discussion_repository.dart';
import '../../domain/question_model.dart';

final discussionRepositoryProvider =
    Provider<DiscussionRepository>((ref) => RestDiscussionRepository(ref.watch(apiClientProvider)));

/// (courseId, unansweredOnly)
final courseQuestionsProvider = FutureProvider.autoDispose
    .family<QuestionPage, (String, bool)>((ref, args) =>
        ref.watch(discussionRepositoryProvider).courseQuestions(args.$1, unanswered: args.$2));

final instructorInboxProvider = FutureProvider.autoDispose.family<QuestionPage, bool>(
    (ref, unanswered) => ref.watch(discussionRepositoryProvider).instructorInbox(unanswered: unanswered));

final questionThreadProvider = FutureProvider.autoDispose
    .family<QuestionThread, String>((ref, id) => ref.watch(discussionRepositoryProvider).thread(id));
