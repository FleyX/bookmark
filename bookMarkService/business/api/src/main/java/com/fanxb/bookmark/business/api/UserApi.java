package com.fanxb.bookmark.business.api;

/**
 * @author fanxb
 * @date 2021/8/20 下午2:12
 */
public interface UserApi {
    /**
     * 获取用户书签版本
     *
     * @param userId 用户id
     * @return 当前版本
     */
    int getVersion(int userId);

    /**
     * 版本自增
     *
     * @param userId 用户id
     */
    void versionPlus(int userId);

    /**
     * 更新所有用户的version
     *
     * @author fanxb
     * @date 2021/3/13
     **/
    void allUserVersionPlus();
}
