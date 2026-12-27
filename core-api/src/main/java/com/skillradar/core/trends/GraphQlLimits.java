package com.skillradar.core.trends;

import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

import graphql.analysis.FieldComplexityCalculator;
import graphql.analysis.MaxQueryComplexityInstrumentation;
import graphql.analysis.MaxQueryDepthInstrumentation;
import graphql.execution.instrumentation.Instrumentation;

/**
 * Bounds the work one /graphql request can cause. The endpoint is public and
 * every root field is a request to the analytics service (cached only per
 * exact arguments), so a query with a thousand aliases was a thousand
 * analytics requests. Every root field costs {@value #ROOT_FIELD_COST},
 * nested fields nothing (they are plain data, resolved from the same
 * response): at most {@value #MAX_COST} / {@value #ROOT_FIELD_COST} root
 * fields per request. The web app sends one.
 */
@Configuration
class GraphQlLimits {

    static final int ROOT_FIELD_COST = 10;
    static final int MAX_COST = 100;
    // GraphiQL's introspection query is about 13 levels deep.
    static final int MAX_DEPTH = 20;

    static final FieldComplexityCalculator ROOT_FIELDS = (env, childComplexity) ->
            env.getParentType().getName().equals("Query") ? ROOT_FIELD_COST + childComplexity : childComplexity;

    @Bean
    Instrumentation maxQueryComplexity() {
        return new MaxQueryComplexityInstrumentation(MAX_COST, ROOT_FIELDS);
    }

    @Bean
    Instrumentation maxQueryDepth() {
        return new MaxQueryDepthInstrumentation(MAX_DEPTH);
    }
}
