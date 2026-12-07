import 'package:ab_learning/core/widgets/course_thumbnail.dart';
import 'package:ab_learning/features/learning/data/firebase_progress_repository.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('coursePercent', () {
    test('counts completed lessons out of every lesson of the course', () {
      // Only lesson 1 of 3 opened and finished: 33%, not 100%.
      expect(coursePercent(completedLessons: 1, totalLessons: 3), closeTo(33.3, 0.1));
      expect(coursePercent(completedLessons: 3, totalLessons: 3), 100);
      expect(coursePercent(completedLessons: 0, totalLessons: 4), 0);
    });

    test('never exceeds 100% and falls back when the count is unknown', () {
      expect(coursePercent(completedLessons: 5, totalLessons: 3), 100);
      expect(coursePercent(completedLessons: 2, totalLessons: 0, fallback: 40), 40);
    });
  });

  group('CourseThumbnail', () {
    testWidgets('an empty URL shows the placeholder, not a broken image',
        (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: Scaffold(
          body: CourseThumbnail(url: '', seed: 'Flutter', width: 120, height: 80),
        ),
      ));
      expect(find.byIcon(Icons.school_rounded), findsOneWidget);
      expect(find.byType(Image), findsNothing);
    });

    testWidgets('a URL is loaded as an image', (tester) async {
      await tester.pumpWidget(const MaterialApp(
        home: Scaffold(
          body: CourseThumbnail(url: 'https://example.test/a.png', seed: 'x'),
        ),
      ));
      expect(find.byType(Image), findsOneWidget);
    });

    test('each course keeps the same placeholder color', () {
      final a = CourseThumbnail.paletteIndex('Flutter พื้นฐาน');
      expect(CourseThumbnail.paletteIndex('Flutter พื้นฐาน'), a);
      expect(a, inInclusiveRange(0, 5));
    });
  });
}
