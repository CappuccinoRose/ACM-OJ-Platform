package com.oj.problem;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.core.JsonToken;
import com.fasterxml.jackson.databind.DeserializationContext;
import com.fasterxml.jackson.databind.JsonDeserializer;
import com.fasterxml.jackson.databind.annotation.JsonDeserialize;
import com.fasterxml.jackson.databind.util.AccessPattern;
import java.io.IOException;

/** 三态可空字符串：区分「未出现」与「显式 null」。 */
@JsonDeserialize(using = OptionalString.Deserializer.class)
public class OptionalString {

    public final boolean set;
    public final String value;

    public OptionalString(boolean set, String value) {
        this.set = set;
        this.value = value;
    }

    public static class Deserializer extends JsonDeserializer<OptionalString> {

        @Override
        public OptionalString deserialize(JsonParser parser, DeserializationContext context) throws IOException {
            if (parser.hasToken(JsonToken.VALUE_NULL)) {
                return new OptionalString(true, null);
            }
            if (parser.hasToken(JsonToken.VALUE_STRING)) {
                return new OptionalString(true, parser.getText());
            }
            return (OptionalString) context.handleUnexpectedToken(OptionalString.class, parser);
        }

        @Override
        public OptionalString getNullValue(DeserializationContext context) {
            return new OptionalString(true, null);
        }

        @Override
        public AccessPattern getNullAccessPattern() {
            return AccessPattern.DYNAMIC;
        }
    }
}
