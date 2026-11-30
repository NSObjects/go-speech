/* CI fixture generator only. Input: mono 8 kHz signed 16-bit LE PCM.
 * Output: AMR-NB storage format, MR122, 20 ms per frame. */
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <opencore-amrnb/interf_enc.h>

int main(int argc, char **argv) {
    if (argc != 3) {
        fprintf(stderr, "usage: %s input.pcm output.amr\n", argv[0]);
        return 1;
    }
    FILE *in = fopen(argv[1], "rb");
    if (!in) {
        perror("input");
        return 1;
    }
    FILE *out = fopen(argv[2], "wb");
    if (!out) {
        perror("output");
        fclose(in);
        return 1;
    }
    void *state = Encoder_Interface_init(0);
    int ok = state != NULL && fwrite("#!AMR\n", 1, 6, out) == 6;
    unsigned char raw[320], frame[32];
    short pcm[160];
    size_t frames = 0;
    while (ok) {
        size_t n = fread(raw, 1, sizeof(raw), in);
        if (ferror(in) || n % 2 != 0) {
            ok = 0;
            break;
        }
        if (n == 0) break;
        memset(raw + n, 0, sizeof(raw) - n);
        for (size_t i = 0; i < 160; ++i) {
            int value = (int)raw[2*i] + 256 * (int)raw[2*i+1];
            pcm[i] = (short)(value >= 32768 ? value - 65536 : value);
        }
        int count = Encoder_Interface_Encode(state, MR122, pcm, frame, 0);
        if (count != 32 || fwrite(frame, 1, (size_t)count, out) != (size_t)count) {
            ok = 0;
            break;
        }
        ++frames;
    }
    if (state) Encoder_Interface_exit(state);
    fclose(in);
    if (fclose(out) != 0) ok = 0;
    if (!ok || frames == 0) {
        fprintf(stderr, "AMR-NB fixture generation failed\n");
        return 1;
    }
    return 0;
}
