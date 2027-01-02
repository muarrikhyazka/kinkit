import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../state/data_providers.dart';

/// Optional event name, with names already in use as one-tap chips.
class EventField extends ConsumerWidget {
  final TextEditingController controller;
  final bool autofocus;

  const EventField({super.key, required this.controller, this.autofocus = false});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final events = ref.watch(eventReportProvider(null)).valueOrNull?.events ?? const [];
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        TextFormField(
          controller: controller,
          autofocus: autofocus,
          maxLength: 60,
          textCapitalization: TextCapitalization.sentences,
          decoration: const InputDecoration(labelText: 'Event (optional)', counterText: ''),
        ),
        if (events.isNotEmpty)
          Wrap(
            spacing: 8,
            children: [
              for (final e in events.take(6)) ActionChip(label: Text(e.name), onPressed: () => controller.text = e.name),
            ],
          ),
      ],
    );
  }
}
