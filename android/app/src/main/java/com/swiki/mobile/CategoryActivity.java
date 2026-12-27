package com.swiki.mobile;

import android.app.Activity;
import android.content.Intent;
import android.graphics.Color;
import android.os.Bundle;
import android.view.View;
import android.view.ViewGroup;
import android.widget.BaseAdapter;
import android.widget.CheckBox;
import android.widget.ListView;
import android.widget.TextView;

import java.util.ArrayList;
import java.util.List;

public class CategoryActivity extends Activity {
    static final String EXTRA_CATEGORY_ID = "category_id";
    static final String EXTRA_CATEGORY_NAME = "category_name";
    private static final int READ_COLOR = Color.rgb(129, 199, 132);

    private final List<Db.PageItem> pages = new ArrayList<>();
    private PageAdapter adapter;
    private TextView emptyView;
    private Db db;
    private ReadStatus readStatus;
    private long categoryId;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_list);

        EdgeToEdge.apply(findViewById(R.id.root));

        categoryId = getIntent().getLongExtra(EXTRA_CATEGORY_ID, -1);
        String categoryName = getIntent().getStringExtra(EXTRA_CATEGORY_NAME);
        if (categoryName == null || categoryName.isEmpty()) {
            categoryName = "SWiki";
        }
        ((TextView) findViewById(R.id.header)).setText(categoryName);

        emptyView = findViewById(R.id.empty);
        ListView listView = findViewById(R.id.list);
        listView.setEmptyView(emptyView);

        readStatus = new ReadStatus(this);
        adapter = new PageAdapter();
        listView.setAdapter(adapter);
        listView.setOnItemClickListener((parent, view, position, id) -> {
            Db.PageItem page = pages.get(position);
            Intent intent = new Intent(this, ArticleActivity.class);
            intent.putExtra(ArticleActivity.EXTRA_PAGE_ID, page.id);
            startActivity(intent);
        });

        db = new Db(this);
        loadPages();
    }

    private void loadPages() {
        pages.clear();

        if (!db.exists()) {
            emptyView.setText("Nog geen gegevens beschikbaar.");
        } else {
            pages.addAll(db.getPages(categoryId));
            if (pages.isEmpty()) {
                emptyView.setText("Geen pagina's in deze categorie.");
            }
        }

        adapter.notifyDataSetChanged();
    }

    private final class PageAdapter extends BaseAdapter {
        @Override
        public int getCount() {
            return pages.size();
        }

        @Override
        public Db.PageItem getItem(int position) {
            return pages.get(position);
        }

        @Override
        public long getItemId(int position) {
            return pages.get(position).id;
        }

        @Override
        public View getView(int position, View convertView, ViewGroup parent) {
            View row = convertView;
            if (row == null) {
                row = getLayoutInflater().inflate(R.layout.item_page, parent, false);
            }

            Db.PageItem page = pages.get(position);
            TextView title = row.findViewById(R.id.page_title);
            CheckBox checkBox = row.findViewById(R.id.read_checkbox);

            title.setText(page.title);
            boolean isRead = readStatus.isRead(page.id);
            title.setTextColor(isRead ? READ_COLOR : Color.WHITE);
            checkBox.setOnCheckedChangeListener(null);
            checkBox.setChecked(isRead);
            checkBox.setOnCheckedChangeListener((buttonView, checked) -> {
                readStatus.setRead(page.id, checked);
                title.setTextColor(checked ? READ_COLOR : Color.WHITE);
            });

            return row;
        }
    }
}
