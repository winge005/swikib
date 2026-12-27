package com.swiki.mobile;

import android.view.View;

final class EdgeToEdge {
    private EdgeToEdge() {
    }

    @SuppressWarnings("deprecation")
    static void apply(View root) {
        root.setOnApplyWindowInsetsListener((view, insets) -> {
            view.setPadding(
                    insets.getSystemWindowInsetLeft(),
                    insets.getSystemWindowInsetTop(),
                    insets.getSystemWindowInsetRight(),
                    insets.getSystemWindowInsetBottom());
            return insets;
        });
        root.requestApplyInsets();
    }
}
