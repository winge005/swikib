package com.swiki.mobile;

import android.content.Context;
import android.database.Cursor;
import android.database.sqlite.SQLiteDatabase;

import java.io.File;
import java.util.ArrayList;
import java.util.List;

final class Db {
    static final String DB_NAME = "swiki.db";

    static final class Category {
        final long id;
        final String name;
        final int count;

        Category(long id, String name, int count) {
            this.id = id;
            this.name = name;
            this.count = count;
        }
    }

    static final class PageItem {
        final long id;
        final String title;

        PageItem(long id, String title) {
            this.id = id;
            this.title = title;
        }
    }

    static final class Article {
        final String title;
        final String category;
        final String contentHtml;

        Article(String title, String category, String contentHtml) {
            this.title = title;
            this.category = category;
            this.contentHtml = contentHtml;
        }
    }

    static final class ImageData {
        final String mime;
        final byte[] data;

        ImageData(String mime, byte[] data) {
            this.mime = mime;
            this.data = data;
        }
    }

    private final File dbFile;

    Db(Context context) {
        this.dbFile = new File(context.getFilesDir(), DB_NAME);
    }

    boolean exists() {
        return dbFile.exists() && dbFile.length() > 0;
    }

    private SQLiteDatabase open() {
        if (!exists()) {
            return null;
        }
        return SQLiteDatabase.openDatabase(dbFile.getAbsolutePath(), null, SQLiteDatabase.OPEN_READONLY);
    }

    List<Category> getCategories() {
        List<Category> result = new ArrayList<>();
        SQLiteDatabase db = open();
        if (db == null) {
            return result;
        }

        try (Cursor cursor = db.rawQuery(
                "SELECT c.id, c.name, COUNT(p.id) FROM categories c " +
                        "LEFT JOIN pages p ON p.category_id = c.id " +
                        "GROUP BY c.id, c.name, c.position " +
                        "ORDER BY c.position, c.name COLLATE NOCASE",
                null)) {
            while (cursor.moveToNext()) {
                result.add(new Category(cursor.getLong(0), cursor.getString(1), cursor.getInt(2)));
            }
        } finally {
            db.close();
        }

        return result;
    }

    List<PageItem> getPages(long categoryId) {
        List<PageItem> result = new ArrayList<>();
        SQLiteDatabase db = open();
        if (db == null) {
            return result;
        }

        try (Cursor cursor = db.rawQuery(
                "SELECT id, title FROM pages WHERE category_id = ? ORDER BY position, title COLLATE NOCASE",
                new String[]{String.valueOf(categoryId)})) {
            while (cursor.moveToNext()) {
                result.add(new PageItem(cursor.getLong(0), cursor.getString(1)));
            }
        } finally {
            db.close();
        }

        return result;
    }

    Article getArticle(long pageId) {
        SQLiteDatabase db = open();
        if (db == null) {
            return null;
        }

        try (Cursor cursor = db.rawQuery(
                "SELECT p.title, p.content_html, c.name FROM pages p " +
                        "LEFT JOIN categories c ON c.id = p.category_id WHERE p.id = ?",
                new String[]{String.valueOf(pageId)})) {
            if (cursor.moveToFirst()) {
                return new Article(cursor.getString(0), cursor.getString(2), cursor.getString(1));
            }
        } finally {
            db.close();
        }

        return null;
    }

    ImageData getImage(String key) {
        SQLiteDatabase db = open();
        if (db == null) {
            return null;
        }

        try (Cursor cursor = db.rawQuery("SELECT mime, data FROM images WHERE key = ?", new String[]{key})) {
            if (cursor.moveToFirst()) {
                byte[] data = cursor.getBlob(1);
                if (data != null) {
                    return new ImageData(cursor.getString(0), data);
                }
            }
        } finally {
            db.close();
        }

        return null;
    }
}
