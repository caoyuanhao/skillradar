package com.skillradar.core.resume;

import java.io.IOException;

import org.apache.pdfbox.Loader;
import org.apache.pdfbox.pdmodel.PDDocument;
import org.apache.pdfbox.text.PDFTextStripper;

/** Plain text of a résumé PDF, with limits that keep a hostile file cheap to reject. */
final class PdfText {

    static final int MAX_PAGES = 10;
    static final int MIN_CHARS = 200; // less than this is almost certainly a scanned image

    /** The PDF cannot be used (not a PDF, encrypted, too long, or no text layer). */
    static class Unusable extends RuntimeException {
        Unusable(String message) {
            super(message);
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
        try (PDDocument doc = Loader.loadPDF(bytes)) {
            if (doc.isEncrypted()) {
                throw new Unusable("the PDF is password-protected");
            }
            if (doc.getNumberOfPages() > MAX_PAGES) {
                throw new Unusable("the PDF has more than " + MAX_PAGES + " pages");
            }
            String text = new PDFTextStripper().getText(doc).replace(' ', ' ').strip();
            if (text.length() < MIN_CHARS) {
                throw new Unusable("no text found in the PDF (is it a scanned image?)");
            }
            return text;
        } catch (IOException e) {
            throw new Unusable("the PDF could not be read");
        }
    }
}
