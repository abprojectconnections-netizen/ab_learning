// lib/features/marketplace/data/course_repository.dart
import '../domain/course_model.dart';

abstract class CourseRepository {
  Future<List<CourseModel>> getPublishedCourses({String? categoryId});
  Future<CourseModel?> getCourseById(String courseId);
  Future<List<CourseModel>> searchCourses(String query);
  Future<List<CategoryModel>> getCategories();
  Future<List<CourseModel>> getInstructorCourses(String instructorId);
  Future<String> createCourse({required String title, required String description, required double price, required String categoryId});
  Future<void> addSection(String courseId, String title);
  Future<void> addLecture(String courseId, String sectionId, String title);
  Future<void> publishCourse(String courseId);

  // ---- instructor: manage an own draft (or rejected) course -------------

  /// The course as its owner sees it, drafts included (the public
  /// [getCourseById] only returns published courses on the Go API).
  Future<CourseModel?> getCourseForEditing(String courseId);
  Future<void> updateCourse(String courseId,
      {required String title, required String description, required double price, required String categoryId});
  Future<void> renameSection(String courseId, String sectionId, String title);
  Future<void> renameLecture(String courseId, String lectureId, String title);

  /// Whether this backend can delete courses, sections and lectures
  /// (the Go API can; Firestore rules forbid deletes).
  bool get supportsDelete;
  Future<void> deleteCourse(String courseId);
  Future<void> deleteSection(String courseId, String sectionId);
  Future<void> deleteLecture(String courseId, String lectureId);
}
