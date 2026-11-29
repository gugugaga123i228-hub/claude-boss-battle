package com.cbb.game;

import android.app.Activity;
import android.content.Intent;
import android.net.Uri;
import android.webkit.*;
import java.io.InputStream;

public class AppClient extends WebViewClient {
    final Activity a;
    AppClient(Activity a) { this.a = a; }

    @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) {
        String url = r.getUrl().toString();
        if (url.startsWith(MainActivity.HOST)) {
            String p = r.getUrl().getPath();
            if (p == null || p.length() <= 1) p = "/index.html";
            try {
                InputStream in = a.getAssets().open(p.substring(1));
                String mime = p.endsWith(".html") ? "text/html" : "application/octet-stream";
                return new WebResourceResponse(mime, "utf-8", in);
            } catch (Exception e) { return null; }
        }
        return null;
    }

    @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
        String u = r.getUrl().toString();
        if (u.startsWith(MainActivity.HOST)) return false;
        try { a.startActivity(new Intent(Intent.ACTION_VIEW, r.getUrl())); } catch (Exception e) {}
        return true;
    }
}
