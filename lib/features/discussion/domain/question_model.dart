// lib/features/discussion/domain/question_model.dart

/// A learner's question in a course's Q&A.
class CourseQuestion {
  final String id;
  final String courseId;
  final String courseTitle;
  final String title;
  final String content;
  final String authorName;
  final int answerCount;
  final bool answeredByInstructor;
  final bool isMine;
  final DateTime createdAt;

  const CourseQuestion({
    required this.id,
    required this.courseId,
    required this.courseTitle,
    required this.title,
    required this.content,
    required this.authorName,
    required this.answerCount,
    required this.answeredByInstructor,
    required this.isMine,
    required this.createdAt,
  });

  factory CourseQuestion.fromJson(Map<String, dynamic> j) => CourseQuestion(
        id: '${j['id']}',
        courseId: '${j['course_id']}',
        courseTitle: '${j['course_title'] ?? ''}',
        title: '${j['title'] ?? ''}',
        content: '${j['content'] ?? ''}',
        authorName: '${j['author_name'] ?? ''}',
        answerCount: (j['answer_count'] as num?)?.toInt() ?? 0,
        answeredByInstructor: j['answered_by_instructor'] == true,
        isMine: j['is_mine'] == true,
        createdAt: DateTime.tryParse('${j['created_at']}')?.toLocal() ?? DateTime.now(),
      );
}

/// One answer to a question.
class QuestionAnswer {
  final String id;
  final String content;
  final String authorName;
  final bool isInstructor;
  final bool isMine;
  final DateTime createdAt;

  const QuestionAnswer({
    required this.id,
    required this.content,
    required this.authorName,
    required this.isInstructor,
    required this.isMine,
    required this.createdAt,
  });

  factory QuestionAnswer.fromJson(Map<String, dynamic> j) => QuestionAnswer(
        id: '${j['id']}',
        content: '${j['content'] ?? ''}',
        authorName: '${j['author_name'] ?? ''}',
        isInstructor: j['is_instructor'] == true,
        isMine: j['is_mine'] == true,
        createdAt: DateTime.tryParse('${j['created_at']}')?.toLocal() ?? DateTime.now(),
      );
}

/// A question with its answers, oldest first.
class QuestionThread {
  final CourseQuestion question;
  final List<QuestionAnswer> answers;
  const QuestionThread(this.question, this.answers);
}

/// One page of questions and how many there are in total.
class QuestionPage {
  final List<CourseQuestion> items;
  final int total;
  const QuestionPage(this.items, this.total);
}
