package com.skillradar.core.resume;

import java.io.IOException;
import java.io.InputStream;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.zip.InflaterInputStream;

import org.apache.pdfbox.Loader;
import org.apache.pdfbox.cos.COSArray;
import org.apache.pdfbox.cos.COSBase;
import org.apache.pdfbox.cos.COSDocument;
import org.apache.pdfbox.cos.COSName;
import org.apache.pdfbox.cos.COSStream;
import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.text.PDFTextStripper;
import org.apache.pdfbox.text.TextPosition;

/**
 * Plain text of a résumé PDF, with limits that keep a hostile file cheap to reject.
 *
 * <p>The 5 MB upload cap says little about memory: Flate compresses ~1000:1,
 * and PDFBox keeps one object per extracted character. A 1.5 KB PDF with one
 * long string of text exhausted a 384 MB heap (the container's), and one
 * huge string token runs out of memory while it is parsed, before any
 * per-character check can run. Hence three limits:
 * <ul>
 *   <li>Before PDFBox reads any stream, every Flate stream is inflated into
 *       a counter, never into memory: at most {@link #MAX_INFLATED_BYTES} in
 *       total. (Asking PDFBox for the decoded stream would itself decode it
 *       into memory.)
 *   <li>At most {@link #MAX_CHARS} characters are extracted.
 *   <li>At most {@link #CONCURRENT} PDFs are parsed at once.
 * </ul>
 */
final class PdfText {

    static final int MAX_PAGES = 10;
    static final int MIN_CHARS = 200; // less than this is almost certainly a scanned image
    /** Ten dense pages are ~50k characters. */
    static final int MAX_CHARS = 100_000;
    /** Text, fonts and a photo of a normal résumé inflate to a few MB. */
    static final long MAX_INFLATED_BYTES = 32L << 20;
    static final int CONCURRENT = 2;

    private static final Semaphore PARSERS = new Semaphore(CONCURRENT);

    /** The PDF cannot be used (not a PDF, encrypted, too long, or no text layer). */
    static class Unusable extends RuntimeException {
        Unusable(String message) {
            super(message);
        }
    }

    private static final class TooMuchText extends RuntimeException {
        TooMuchText() {
            super(null, null, false, false);
        }
    }

    /** Stops after {@link #MAX_CHARS} characters instead of collecting them all. */
    private static final class CappedStripper extends PDFTextStripper {
        private int seen;

        @Override
        protected void processTextPosition(TextPosition text) {
            if (++seen > MAX_CHARS) {
                throw new TooMuchText();
            }
            super.processTextPosition(text);
        }
    }

    private PdfText() {}

    static boolean looksLikePdf(byte[] bytes) {
        return bytes.length >= 5 && bytes[0] == '%' && bytes[1] == 'P' && bytes[2] == 'D' && bytes[3] == 'F'
                && bytes[4] == '-';
    }

    static String extract(byte[] bytes) {
        if (!looksLikePdf(bytes)) {
            throw new Unusable("the file is not a PDF");
        }
        boolean acquired = false;
        try {
            acquired = PARSERS.tryAcquire(20, TimeUnit.SECONDS);
            if (!acquired) {
                throw new Unusable("the server is busy reading other résumés; try again in a minute");
            }
            return parse(bytes);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new Unusable("interrupted");
        } finally {
            if (acquired) {
                PARSERS.release();
            }
        }
    }

    private static String parse(byte[] bytes) {
        try (PDDocument doc = Loader.loadPDF(bytes)) {
            if (doc.isEncrypted()) {
                throw new Unusable("the PDF is password-protected");
            }
            checkInflatedSize(doc.getDocument());
            if (doc.getNumberOfPages() > MAX_PAGES) {
                throw new Unusable("the PDF has more than " + MAX_PAGES + " pages");
            }
            String text = new CappedStripper().getText(doc).replace(' ', ' ').strip();
            if (text.length() < MIN_CHARS) {
                throw new Unusable("no text found in the PDF (is it a scanned image?)");
            }
            return text;
        } catch (TooMuchText e) {
            throw new Unusable("the PDF has more than " + MAX_CHARS + " characters of text");
        } catch (IOException e) {
            throw new Unusable("the PDF could not be read");
        }
    }

    /**
     * Sums the inflated size of every Flate stream stored at the top level of
     * the file (content, fonts, images, form XObjects and the object streams
     * that hold the other objects), reading through a counter. Runs before
     * anything dereferences an object inside an object stream.
     */
    static void checkInflatedSize(COSDocument cos) throws IOException {
        long total = 0;
        byte[] buf = new byte[64 * 1024];
        for (var entry : cos.getXrefTable().entrySet()) {
            if (entry.getValue() == null || entry.getValue() <= 0) {
                continue; // free, or inside an object stream (streams never are)
            }
            if (!(cos.getObjectFromPool(entry.getKey()).getObject() instanceof COSStream stream)
                    || !onlyFlate(stream.getFilters())) {
                continue;
            }
            try (InputStream in = new InflaterInputStream(stream.createRawInputStream())) {
                for (int n; (n = in.read(buf)) > 0; ) {
                    total += n;
                    if (total > MAX_INFLATED_BYTES) {
                        throw new Unusable("the PDF is too large once decompressed");
                    }
                }
            } catch (java.util.zip.ZipException e) {
                // corrupt stream: PDFBox reads what it can, and so is it counted
            }
        }
    }

    private static boolean onlyFlate(COSBase filters) {
        if (filters instanceof COSArray a) {
            return a.size() == 1 && onlyFlate(a.getObject(0));
        }
        return COSName.FLATE_DECODE.equals(filters) || COSName.FLATE_DECODE_ABBREVIATION.equals(filters);
    }
}
