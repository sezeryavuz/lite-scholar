// SPDX-License-Identifier: Apache-2.0
// Read one bounded grayscale plane without a general image decoder.
#include "../pdf/isolation.h"
#include <tesseract/capi.h>

static int words(TessResultIterator *it, int width, int height) {
    unsigned count = 0;
    emit("LSO2", 4);
    do {
        char *word = TessResultIteratorGetUTF8Text(it, RIL_WORD);
        if (!word) continue;
        size_t n = strlen(word);
        int left, top, right, bottom;
        float score = TessResultIteratorConfidence(it, RIL_WORD);
        if (++count > 20000 || n == 0 || n > 4096 || !isfinite(score) ||
            !TessPageIteratorBoundingBox(TessResultIteratorGetPageIterator(it),
                                         RIL_WORD, &left, &top, &right, &bottom) ||
            left < 0 || top < 0 || right <= left || right > width ||
            bottom <= top || bottom > height) {
            TessDeleteText(word);
            return 9;
        }
        number(n);
        emit(word, n);
        TessDeleteText(word);
        number(left);
        number(top);
        number(right);
        number(bottom);
        number(score < 0 ? 0 : score > 100 ? 100 : score);
    } while (TessResultIteratorNext(it, RIL_WORD));
    number(0);
    return 0;
}

static int page(TessBaseAPI *api) {
    uint32_t dims[2];
    if (fread(dims, 4, 2, stdin) != 2) return 4;
    uint32_t w = dims[0], h = dims[1];
    if (!w || w > 4096 || !h || h > 4096) return 5;
    unsigned char *image = malloc(w * h);
    if (!image) return 6;
    int result = 6;
    if (fread(image, 1, w * h, stdin) == w * h && fgetc(stdin) == EOF && !ferror(stdin)) {
        TessBaseAPISetImage(api, image, w, h, 1, w);
        TessBaseAPISetSourceResolution(api, 300);
        TessBaseAPISetPageSegMode(api, PSM_SINGLE_BLOCK);
        result = 7;
        if (!TessBaseAPIRecognize(api, NULL)) {
            TessResultIterator *it = TessBaseAPIGetIterator(api);
            if (it) {
                result = words(it, w, h);
                TessResultIteratorDelete(it);
            }
        }
    }
    free(image);
    return result;
}

int main(int argc, char **argv) {
    if (argc != 3 || (strcmp(argv[1], "eng") && strcmp(argv[1], "tur")) ||
        (strcmp(argv[2], "check") && strcmp(argv[2], "page"))) return 1;
    limit(RLIMIT_CPU, 25);
    limit(RLIMIT_CORE, 0);
    limit(RLIMIT_FSIZE, 0);
#ifdef __linux__
    limit(RLIMIT_AS, 1024 * 1024 * 1024);
#endif
    isolate();
    if (canaries()) return 3;
    // Exact sizes of the two pinned packs. The parent hashes the same bytes.
    const int length = strcmp(argv[1], "eng") == 0 ? 4113088 : 4550554;
    char *model = malloc(length);
    if (!model) return 2;
    int result = 2;
    TessBaseAPI *api = TessBaseAPICreate();
    if (api && !strcmp(TessVersion(), "5.5.5") &&
        fread(model, 1, length, stdin) == (size_t)length &&
        !TessBaseAPIInit5(api, model, length, argv[1], OEM_LSTM_ONLY,
                          NULL, 0, NULL, NULL, 0, 1)) {
        if (!strcmp(argv[2], "check")) {
            if (fgetc(stdin) == EOF && !ferror(stdin)) {
                puts("OCR containment active");
                result = 0;
            }
        } else {
            result = page(api);
        }
    }
    if (api) TessBaseAPIDelete(api);
    free(model);
    return result;
}
