package com.swiki.mobile;

import android.content.Context;
import android.content.SharedPreferences;

import java.util.HashSet;
import java.util.Set;

final class ReadStatus {
    private static final String PREFS_NAME = "read_status";
    private static final String KEY_READ_PAGES = "read_pages";

    private final SharedPreferences preferences;

    ReadStatus(Context context) {
        preferences = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE);
    }

    boolean isRead(long pageId) {
        Set<String> readPages = preferences.getStringSet(KEY_READ_PAGES, null);
        return readPages != null && readPages.contains(String.valueOf(pageId));
    }

    void setRead(long pageId, boolean read) {
        Set<String> readPages = new HashSet<>(preferences.getStringSet(KEY_READ_PAGES, new HashSet<>()));
        if (read) {
            readPages.add(String.valueOf(pageId));
        } else {
            readPages.remove(String.valueOf(pageId));
        }
        preferences.edit().putStringSet(KEY_READ_PAGES, readPages).apply();
    }
}
