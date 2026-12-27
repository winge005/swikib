package com.swiki.mobile;

import android.app.Activity;
import android.content.Intent;
import android.graphics.Color;
import android.net.Uri;
import android.os.Bundle;
import android.util.Base64;
import android.webkit.WebResourceRequest;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import android.widget.Toast;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

public class ArticleActivity extends Activity {
    static final String EXTRA_PAGE_ID = "page_id";

    private static final Pattern IMAGE_PATTERN = Pattern.compile("swiki-image:([A-Za-z0-9._-]+)");

    private static final String ARTICLE_CSS =
            "html,body{margin:0;padding:0;background:#111111;color:#eeeeee;}" +
            "body{padding:16px;font-family:system-ui,-apple-system,'Segoe UI',Roboto,sans-serif;line-height:1.6;word-wrap:break-word;}" +
            "h1,h2,h3{line-height:1.25;}" +
            "a{color:#64b5f6;}" +
            ".content{overflow-wrap:anywhere;}" +
            "img{max-width:100%;height:auto;}" +
            "pre{overflow-x:auto;padding:0.75rem;border-radius:0.5rem;background:#000000;}" +
            "code{background:#000000;padding:0.1rem 0.3rem;border-radius:0.25rem;}" +
            "pre code{padding:0;}" +
            "blockquote{margin-left:0;padding-left:1rem;border-left:3px solid #333333;color:#9e9e9e;}" +
            "table{display:block;overflow-x:auto;border-collapse:collapse;}" +
            "th,td{padding:0.35rem 0.6rem;border:1px solid #333333;}";

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_article);

        EdgeToEdge.apply(findViewById(R.id.root));
        WebView webView = findViewById(R.id.webview);
        long pageId = getIntent().getLongExtra(EXTRA_PAGE_ID, -1);

        Db db = new Db(this);
        Db.Article article = db.getArticle(pageId);
        if (article == null) {
            Toast.makeText(this, "Artikel niet gevonden", Toast.LENGTH_LONG).show();
            finish();
            return;
        }

        ((android.widget.TextView) findViewById(R.id.header)).setText(article.title);

        String html = resolveImages(article.contentHtml, db);
        String page = "<!doctype html><html><head><meta charset=\"utf-8\">" +
                "<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">" +
                "<style>" + ARTICLE_CSS + "</style></head><body>" + html + "</body></html>";

        WebSettings settings = webView.getSettings();
        settings.setJavaScriptEnabled(false);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setLoadWithOverviewMode(true);
        settings.setUseWideViewPort(true);

        webView.setBackgroundColor(Color.parseColor("#111111"));
        webView.setWebViewClient(new WebViewClient() {
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                Uri uri = request.getUrl();
                String scheme = uri.getScheme();
                if ("http".equalsIgnoreCase(scheme) || "https".equalsIgnoreCase(scheme)) {
                    try {
                        startActivity(new Intent(Intent.ACTION_VIEW, uri));
                    } catch (Exception ignored) {
                    }
                }
                return true;
            }
        });

        webView.loadDataWithBaseURL(null, page, "text/html", "UTF-8", null);
    }

    private String resolveImages(String html, Db db) {
        if (html == null) {
            return "";
        }

        Matcher matcher = IMAGE_PATTERN.matcher(html);
        StringBuffer buffer = new StringBuffer();
        while (matcher.find()) {
            String key = matcher.group(1);
            Db.ImageData image = db.getImage(key);
            String replacement = "";
            if (image != null && image.data != null) {
                String base64 = Base64.encodeToString(image.data, Base64.NO_WRAP);
                String mime = image.mime != null ? image.mime : "application/octet-stream";
                replacement = "data:" + mime + ";base64," + base64;
            }
            matcher.appendReplacement(buffer, Matcher.quoteReplacement(replacement));
        }
        matcher.appendTail(buffer);
        return buffer.toString();
    }
}
