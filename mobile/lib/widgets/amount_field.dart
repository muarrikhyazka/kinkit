import 'package:flutter/material.dart';

import '../theme.dart';
import '../util/money.dart';

/// Amount input. In IDR (the default, like the web's MoneyInput) it accepts
/// "25000", "25.000" and shorthand "25k" and "1.5m". With a foreign [currency]
/// the amount is in that currency and may have decimals ("12.50"); the
/// server converts it to IDR on save.
class AmountField extends StatefulWidget {
  final TextEditingController controller;
  final String? label;
  final bool autofocus;
  final bool allowNegative;
  final TextInputAction? textInputAction;
  final String currency;

  const AmountField({
    super.key,
    required this.controller,
    this.label,
    this.autofocus = false,
    this.allowNegative = false,
    this.textInputAction,
    this.currency = 'IDR',
  });

  @override
  State<AmountField> createState() => _AmountFieldState();
}

class _AmountFieldState extends State<AmountField> {
  @override
  void initState() {
    super.initState();
    widget.controller.addListener(_changed);
  }

  @override
  void dispose() {
    widget.controller.removeListener(_changed);
    super.dispose();
  }

  void _changed() => setState(() {});

  bool get _foreign => isForeignEntry(widget.currency);

  /// The parsed amount: IDR shorthand for IDR, decimals for a foreign currency.
  num? _parse(String text) => _foreign ? parseDecimalAmount(text) : parseAmount(text);

  @override
  Widget build(BuildContext context) {
    final text = widget.controller.text.trim();
    final v = _parse(text);
    final String? helper;
    if (text.isEmpty) {
      helper = _foreign ? 'Decimals are fine, like 12.50' : 'Tip: 25k or 1.5m';
    } else if (v == null) {
      helper = null;
    } else {
      helper = _foreign ? '= ${formatOriginal(v, widget.currency)}' : '= ${MoneyFormatter.idr(v)}';
    }
    final meta = currencyMeta[widget.currency];
    return TextFormField(
      controller: widget.controller,
      autofocus: widget.autofocus,
      textInputAction: widget.textInputAction,
      keyboardType: _foreign ? const TextInputType.numberWithOptions(decimal: true) : TextInputType.text,
      decoration: InputDecoration(
        labelText: widget.label ?? (_foreign ? 'Amount' : 'Amount (Rp)'),
        prefixText: _foreign ? '${meta?.symbol ?? widget.currency} ' : 'Rp ',
        helperText: helper,
        helperStyle: TextStyle(color: context.palette.muted),
      ),
      validator: (s) {
        final n = _parse(s ?? '');
        if (n == null) return 'Enter an amount';
        if (n == 0) return 'Amount must not be zero';
        if (n < 0 && !widget.allowNegative) return 'Amount must be positive';
        return null;
      },
    );
  }
}
