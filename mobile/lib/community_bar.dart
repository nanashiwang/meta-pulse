import 'package:material_ui/material_ui.dart';

/// The action opens a route, never an empty tab. Keep logical tab IDs stable
/// even when the iOS layout moves the action to the trailing edge.
class CommunityBar extends StatelessWidget {
  const CommunityBar({
    required this.selected,
    required this.unread,
    required this.onSelect,
    super.key,
  });

  final int selected, unread;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final colors = theme.colorScheme;
    final ios = theme.platform == TargetPlatform.iOS;
    final shape = ios ? BorderRadius.circular(40) : BorderRadius.zero;
    return DecoratedBox(
      decoration: BoxDecoration(
        color: colors.surface,
        border: ios
            ? null
            : Border(top: BorderSide(color: colors.outlineVariant, width: .8)),
      ),
      child: SafeArea(
        top: false,
        minimum: ios
            ? const EdgeInsets.fromLTRB(12, 4, 12, 8)
            : EdgeInsets.zero,
        child: Center(
          heightFactor: 1,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 620),
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: colors.surface,
                borderRadius: shape,
                border: ios ? Border.all(color: colors.outlineVariant) : null,
                boxShadow: ios
                    ? const [
                        BoxShadow(
                          color: Color(0x17162851),
                          blurRadius: 18,
                          offset: Offset(0, 3),
                        ),
                      ]
                    : null,
              ),
              child: Material(
                color: Colors.transparent,
                child: Padding(
                  padding: EdgeInsets.all(ios ? 5 : 6),
                  child: Row(
                    children: [
                      for (final id
                          in ios
                              ? const [0, 1, 3, 4, 2]
                              : const [0, 1, 2, 3, 4])
                        if (id == 2)
                          _Publish(ios: ios, onTap: () => onSelect(2))
                        else
                          Expanded(
                            child: _Destination(
                              id: id,
                              active: selected == id,
                              unread: id == 3 ? unread : 0,
                              onTap: () => onSelect(id),
                            ),
                          ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _Publish extends StatelessWidget {
  const _Publish({required this.ios, required this.onTap});
  final bool ios;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final light = Theme.of(context).brightness == Brightness.light;
    final radius = BorderRadius.circular(ios ? 30 : 16);
    return Padding(
      padding: EdgeInsets.symmetric(horizontal: ios ? 2 : 7),
      child: Tooltip(
        message: '发布',
        child: Material(
          color: light ? const Color(0xff2153ed) : const Color(0xff3765ef),
          borderRadius: radius,
          child: InkWell(
            onTap: onTap,
            borderRadius: radius,
            child: SizedBox.square(
              dimension: 48,
              child: const Icon(
                Icons.add_rounded,
                color: Colors.white,
                size: 30,
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _Destination extends StatelessWidget {
  const _Destination({
    required this.id,
    required this.unread,
    required this.active,
    required this.onTap,
  });
  final int id, unread;
  final bool active;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    final (label, icon) = switch (id) {
      0 => ('首页', Icons.home_outlined),
      1 => ('发现', Icons.explore_outlined),
      3 => ('消息', Icons.forum_outlined),
      _ => ('我的', Icons.person_outline_rounded),
    };
    final ink = active ? colors.primary : colors.onSurfaceVariant;
    final glyph = Icon(icon, size: 23, color: ink);
    return Semantics(
      button: true,
      selected: active,
      onTap: onTap,
      label: unread > 0 ? '$label，$unread 条未读' : label,
      excludeSemantics: true,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(28),
        child: Center(
          heightFactor: 1,
          child: AnimatedContainer(
            duration: MediaQuery.disableAnimationsOf(context)
                ? Duration.zero
                : const Duration(milliseconds: 170),
            curve: Curves.easeOut,
            width: double.infinity,
            constraints: const BoxConstraints(minHeight: 52, maxWidth: 68),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(28),
              color: active ? colors.primaryContainer : Colors.transparent,
            ),
            padding: const EdgeInsets.symmetric(vertical: 5),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                if (unread > 0)
                  Badge(
                    label: Text(unread > 99 ? '99+' : '$unread'),
                    child: glyph,
                  )
                else
                  glyph,
                const SizedBox(height: 1),
                FittedBox(
                  fit: BoxFit.scaleDown,
                  child: Text(
                    label,
                    style: TextStyle(
                      height: 1.25,
                      fontSize: 11,
                      fontWeight: active ? FontWeight.w700 : FontWeight.w500,
                      color: ink,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
