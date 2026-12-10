package com.oj.idgen;

import java.math.BigInteger;
import java.security.SecureRandom;

/** ULID：26 位 Crockford Base32，48 位时间 + 80 位随机。 */
public final class Ulid {

    private static final char[] CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ".toCharArray();
    private static final SecureRandom RANDOM = new SecureRandom();

    private Ulid() {
    }

    public static String next() {
        byte[] value = new byte[16];
        long millis = System.currentTimeMillis();
        value[0] = (byte) (millis >>> 40);
        value[1] = (byte) (millis >>> 32);
        value[2] = (byte) (millis >>> 24);
        value[3] = (byte) (millis >>> 16);
        value[4] = (byte) (millis >>> 8);
        value[5] = (byte) millis;
        byte[] random = new byte[10];
        RANDOM.nextBytes(random);
        System.arraycopy(random, 0, value, 6, 10);

        BigInteger number = new BigInteger(1, value);
        BigInteger base = BigInteger.valueOf(32);
        char[] chars = new char[26];
        for (int i = 25; i >= 0; i--) {
            BigInteger[] quotient = number.divideAndRemainder(base);
            number = quotient[0];
            chars[i] = CROCKFORD[quotient[1].intValue()];
        }
        return new String(chars);
    }
}
