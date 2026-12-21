package com.fanxb.bookmark.common.util;

import com.auth0.jwt.JWT;
import com.auth0.jwt.JWTCreator;
import com.auth0.jwt.JWTVerifier;
import com.auth0.jwt.algorithms.Algorithm;
import com.auth0.jwt.interfaces.Claim;
import com.auth0.jwt.interfaces.DecodedJWT;
import com.fanxb.bookmark.common.exception.CustomException;

import java.util.Date;
import java.util.Map;
import java.util.UUID;

/**
 * 类功能简述：
 * 类功能详述：
 *
 * @author fanxb
 * @date 2019/2/28 18:36
 */
public class JwtUtil {

    /**
     * Description: 生成一个jwt字符串
     *
     * @param map     data携带数据
     * @param secret  秘钥
     * @param timeOut 超时时间（单位ms）
     * @return java.lang.String
     * @author fanxb
     * @date 2019/3/4 17:26
     */
    public static String encode(Map<String, String> map, String secret, long timeOut) {
        Algorithm algorithm = Algorithm.HMAC256(secret);
        Date now = new Date();
        //签发时间用于禁用/重置密码后的 JWT 吊销判断，无 iat 的旧 token 视为签发于 0
        JWTCreator.Builder builder = JWT.create().withJWTId(UUID.randomUUID().toString())
                .withIssuedAt(now).withClaim("iatMs", now.getTime()).withExpiresAt(new Date(now.getTime() + timeOut));
        //设置负载
        map.forEach(builder::withClaim);
        return builder.sign(algorithm);
    }

    /**
     * Description: 解密jwt
     *
     * @param token  token
     * @param secret secret
     * @return java.util.Map<java.lang.String, com.auth0.jwt.interfaces.Claim>
     * @author fanxb
     * @date 2019/3/4 18:14
     */
    public static Map<String, Claim> decode(String token, String secret) {
        if (token == null || token.length() == 0) {
            throw new CustomException("token为空:" + token);
        }
        Algorithm algorithm = Algorithm.HMAC256(secret);
        JWTVerifier jwtVerifier = JWT.require(algorithm).build();
        DecodedJWT decodedJWT = jwtVerifier.verify(token);
        return decodedJWT.getClaims();
    }
}
