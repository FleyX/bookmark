package com.fanxb.bookmark.business.bookmark.constant;

/**
 * 首次同步覆盖方向
 *
 * @author fanxb
 */
public final class BookmarkSyncOverwriteDirection {
    public static final String KEEP_APP = "KEEP_APP";
    public static final String KEEP_BROWSER = "KEEP_BROWSER";

    private BookmarkSyncOverwriteDirection() {
    }

    public static boolean isValid(String value) {
        return KEEP_APP.equals(value) || KEEP_BROWSER.equals(value);
    }
}
