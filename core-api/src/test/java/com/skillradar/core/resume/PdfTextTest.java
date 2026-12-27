package com.skillradar.core.resume;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.zip.Deflater;
import java.util.zip.DeflaterOutputStream;

import org.junit.jupiter.api.Test;

/** Hostile PDFs are rejected before they cost memory; ordinary ones still parse. */
class PdfTextTest {

    /**
     * A one-page PDF, written by hand so the test itself never holds the
     * inflated content: its content stream inflates to {@code prefix},
     * {@code mb} MiB of {@code fill}, then {@code suffix}.
     */
    static byte[] bomb(String prefix, char fill, int mb, String suffix) throws IOException {
        var z = new ByteArrayOutputStream();
        try (var d = new DeflaterOutputStream(z, new Deflater(9))) {
            d.write(prefix.getBytes(StandardCharsets.ISO_8859_1));
            byte[] chunk = new byte[1 << 20];
            Arrays.fill(chunk, (byte) fill);
            for (int i = 0; i < mb; i++) {
                d.write(chunk);
            }
            d.write(suffix.getBytes(StandardCharsets.ISO_8859_1));
        }
        byte[] data = z.toByteArray();
        var out = new ByteArrayOutputStream();
        List<Integer> offsets = new ArrayList<>();
        out.writeBytes("%PDF-1.7\n".getBytes(StandardCharsets.ISO_8859_1));
        String[] objects = {
            "1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n",
            "2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n",
            "3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]"
                    + "/Resources<</Font<</F1<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>>>>>"
                    + "/Contents 4 0 R>>endobj\n",
        };
        for (String o : objects) {
            offsets.add(out.size());
            out.writeBytes(o.getBytes(StandardCharsets.ISO_8859_1));
        }
        offsets.add(out.size());
        out.writeBytes(("4 0 obj<</Length " + data.length + "/Filter/FlateDecode>>stream\n")
                .getBytes(StandardCharsets.ISO_8859_1));
        out.writeBytes(data);
        out.writeBytes("\nendstream endobj\n".getBytes(StandardCharsets.ISO_8859_1));
        int xref = out.size();
        var t = new StringBuilder("xref\n0 5\n0000000000 65535 f \n");
        offsets.forEach(o -> t.append("%010d 00000 n \n".formatted(o)));
        t.append("trailer<</Size 5/Root 1 0 R>>\nstartxref\n").append(xref).append("\n%%EOF\n");
        out.writeBytes(t.toString().getBytes(StandardCharsets.ISO_8859_1));
        return out.toByteArray();
    }

    @Test
    void readsAnOrdinaryResume() throws IOException {
        String line = "Backend engineer with Java, Spring Boot, PostgreSQL and Kafka experience.";
        String text = PdfText.extract(ResumeFlowTest.pdf(line, line, line, line));
        assertThat(text).contains("Spring Boot");
    }

    @Test
    void stopsAfterMaxChars() throws IOException {
        // 2 MiB of text in a 2 KB file: small enough inflated, too many characters
        byte[] pdf = bomb("BT /F1 1 Tf 0 0 Td (", 'A', 2, ") Tj ET");
        assertThat(pdf.length).isLessThan(10_000);
        assertThatThrownBy(() -> PdfText.extract(pdf))
                .isInstanceOf(PdfText.Unusable.class).hasMessageContaining("characters");
    }

    @Test
    void rejectsOneHugeStringBeforeParsingIt() throws IOException {
        // the string token alone would be 64 MiB in memory before any character is counted
        byte[] pdf = bomb("BT /F1 1 Tf 0 0 Td (", 'A', 64, ") Tj ET");
        assertThatThrownBy(() -> PdfText.extract(pdf))
                .isInstanceOf(PdfText.Unusable.class).hasMessageContaining("decompressed");
    }

    @Test
    void rejectsADecompressionBomb() throws IOException {
        byte[] pdf = bomb("", ' ', 48, "");
        assertThat(pdf.length).isLessThan(1_000_000);
        assertThatThrownBy(() -> PdfText.extract(pdf))
                .isInstanceOf(PdfText.Unusable.class).hasMessageContaining("decompressed");
    }
}
