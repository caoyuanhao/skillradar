package com.skillradar.core.trends;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.graphql.execution.DataFetcherExceptionResolverAdapter;
import org.springframework.graphql.execution.ErrorType;
import org.springframework.stereotype.Component;

import graphql.GraphQLError;
import graphql.GraphqlErrorBuilder;
import graphql.schema.DataFetchingEnvironment;

/** Maps analytics failures to GraphQL errors (NOT_FOUND / INTERNAL_ERROR) without leaking internals. */
@Component
public class AnalyticsErrorResolver extends DataFetcherExceptionResolverAdapter {

    private static final Logger log = LoggerFactory.getLogger(AnalyticsErrorResolver.class);

    @Override
    protected GraphQLError resolveToSingleError(Throwable ex, DataFetchingEnvironment env) {
        if (ex instanceof AnalyticsHttp.NotFound nf) {
            return GraphqlErrorBuilder.newError(env)
                    .errorType(ErrorType.NOT_FOUND)
                    .message(nf.getMessage())
                    .build();
        }
        if (ex instanceof AnalyticsHttp.Unavailable u) {
            log.warn("analytics call failed: {}", u.getMessage(), u.getCause());
            return GraphqlErrorBuilder.newError(env)
                    .errorType(ErrorType.INTERNAL_ERROR)
                    .message("trend data is temporarily unavailable")
                    .build();
        }
        return null;
    }
}
