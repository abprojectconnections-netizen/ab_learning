// lib/core/widgets/course_thumbnail.dart
import 'package:flutter/material.dart';

/// A course image, or a colored placeholder when the course has no
/// thumbnail yet or the image cannot be loaded. The placeholder color is
/// derived from [seed] (e.g. the course title) so each course keeps its own.
class CourseThumbnail extends StatelessWidget {
  const CourseThumbnail({
    super.key,
    required this.url,
    required this.seed,
    this.width,
    this.height,
    this.iconSize = 32,
  });

  final String url;
  final String seed;
  final double? width;
  final double? height;
  final double iconSize;

  static const _palette = [
    [Color(0xFF3355FF), Color(0xFF7B5CFF)],
    [Color(0xFF0EA5A4), Color(0xFF22C55E)],
    [Color(0xFFF97316), Color(0xFFF43F5E)],
    [Color(0xFF8B5CF6), Color(0xFFEC4899)],
    [Color(0xFF0284C7), Color(0xFF06B6D4)],
    [Color(0xFFCA8A04), Color(0xFFF97316)],
  ];

  /// Index into the palette for [seed]; stable across runs.
  static int paletteIndex(String seed) =>
      seed.codeUnits.fold<int>(0, (h, c) => (h * 31 + c) & 0x7fffffff) %
      _palette.length;

  Widget _placeholder() {
    final colors = _palette[paletteIndex(seed)];
    return Container(
      width: width,
      height: height,
      decoration: BoxDecoration(
        gradient: LinearGradient(
          colors: colors,
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
        ),
      ),
      alignment: Alignment.center,
      child: Icon(Icons.school_rounded,
          size: iconSize, color: Colors.white.withValues(alpha: 0.9)),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (url.trim().isEmpty) return _placeholder();
    return Image.network(
      url,
      width: width,
      height: height,
      fit: BoxFit.cover,
      errorBuilder: (_, __, ___) => _placeholder(),
    );
  }
}
