package com.skillradar.core.resume;

import java.net.URI;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;

import software.amazon.awssdk.auth.credentials.AwsBasicCredentials;
import software.amazon.awssdk.core.exception.SdkException;
import software.amazon.awssdk.auth.credentials.StaticCredentialsProvider;
import software.amazon.awssdk.core.sync.RequestBody;
import software.amazon.awssdk.http.urlconnection.UrlConnectionHttpClient;
import software.amazon.awssdk.regions.Region;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.S3Configuration;
import software.amazon.awssdk.services.s3.model.BucketAlreadyOwnedByYouException;
import software.amazon.awssdk.services.s3.model.NoSuchBucketException;

/** Private objects in an S3-compatible store (SeaweedFS locally, MinIO in tests). */
@Component
public class ObjectStore {

    private final S3Client s3;
    private final String bucket;
    private volatile boolean bucketReady;

    public ObjectStore(
            @Value("${skillradar.storage.endpoint:http://localhost:8333}") String endpoint,
            @Value("${skillradar.storage.bucket:skillradar-private}") String bucket,
            @Value("${skillradar.storage.access-key:skillradar}") String accessKey,
            @Value("${skillradar.storage.secret-key:skillradar}") String secretKey) {
        this.bucket = bucket;
        this.s3 = S3Client.builder()
                .endpointOverride(URI.create(endpoint))
                .region(Region.US_EAST_1)
                .credentialsProvider(StaticCredentialsProvider.create(AwsBasicCredentials.create(accessKey, secretKey)))
                .serviceConfiguration(S3Configuration.builder().pathStyleAccessEnabled(true).build())
                .httpClientBuilder(UrlConnectionHttpClient.builder())
                .build();
    }

    /** The object store is unreachable or failed. */
    public static class Unavailable extends RuntimeException {
        public Unavailable(Throwable cause) {
            super("file storage is temporarily unavailable", cause);
        }
    }

    public void put(String key, byte[] bytes, String contentType) {
        try {
            ensureBucket();
            s3.putObject(b -> b.bucket(bucket).key(key).contentType(contentType), RequestBody.fromBytes(bytes));
        } catch (SdkException e) {
            throw new Unavailable(e);
        }
    }

    public byte[] get(String key) {
        try {
            return s3.getObjectAsBytes(b -> b.bucket(bucket).key(key)).asByteArray();
        } catch (SdkException e) {
            throw new Unavailable(e);
        }
    }

    public void delete(String key) {
        try {
            s3.deleteObject(b -> b.bucket(bucket).key(key));
        } catch (SdkException e) {
            throw new Unavailable(e);
        }
    }

    private void ensureBucket() {
        if (bucketReady) {
            return;
        }
        try {
            s3.headBucket(b -> b.bucket(bucket));
        } catch (NoSuchBucketException e) {
            try {
                s3.createBucket(b -> b.bucket(bucket));
            } catch (BucketAlreadyOwnedByYouException ignored) {
                // created concurrently
            }
        }
        bucketReady = true;
    }
}
