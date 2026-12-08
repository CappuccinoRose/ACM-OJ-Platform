FROM maven:3.9-eclipse-temurin-17 AS build

WORKDIR /src
COPY pom.xml ./
RUN mvn -B -q dependency:go-offline
COPY src ./src
RUN mvn -B -q -DskipTests package

FROM eclipse-temurin:17-jre
RUN useradd --system --uid 10001 oj
USER 10001
COPY --from=build /src/target/oj-spring-*.jar /app/oj-spring.jar
EXPOSE 8082
ENTRYPOINT ["java", "-jar", "/app/oj-spring.jar"]
