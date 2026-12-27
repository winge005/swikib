package com.swiki.mobile;

import android.app.Activity;
import android.content.Intent;
import android.os.Bundle;
import android.widget.ArrayAdapter;
import android.widget.ListView;
import android.widget.TextView;

import java.util.ArrayList;
import java.util.List;

public class MainActivity extends Activity {
    private final List<Db.Category> categories = new ArrayList<>();
    private final List<String> labels = new ArrayList<>();
    private ArrayAdapter<String> adapter;
    private TextView emptyView;
    private Db db;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_list);

        EdgeToEdge.apply(findViewById(R.id.root));
        ((TextView) findViewById(R.id.header)).setText("SWiki");

        emptyView = findViewById(R.id.empty);
        ListView listView = findViewById(R.id.list);
        listView.setEmptyView(emptyView);

        adapter = new ArrayAdapter<>(this, android.R.layout.simple_list_item_1, labels);
        listView.setAdapter(adapter);
        listView.setOnItemClickListener((parent, view, position, id) -> {
            Db.Category category = categories.get(position);
            Intent intent = new Intent(this, CategoryActivity.class);
            intent.putExtra(CategoryActivity.EXTRA_CATEGORY_ID, category.id);
            intent.putExtra(CategoryActivity.EXTRA_CATEGORY_NAME, category.name);
            startActivity(intent);
        });

        db = new Db(this);
    }

    @Override
    protected void onResume() {
        super.onResume();
        loadCategories();
    }

    private void loadCategories() {
        categories.clear();
        labels.clear();

        if (!db.exists()) {
            emptyView.setText("Nog geen gegevens beschikbaar.\nKlik in Swiki op Export to mobile en daarna Deploy to mobile.");
        } else {
            for (Db.Category category : db.getCategories()) {
                categories.add(category);
                labels.add(category.name + "  (" + category.count + ")");
            }
            if (categories.isEmpty()) {
                emptyView.setText("Geen categorieën gevonden in de database.");
            }
        }

        adapter.notifyDataSetChanged();
    }
}
