"""Trimia runner for the official CrisperWhisper package.

Transcribes one audio file verbatim (fillers, stutters and false starts kept)
with word timestamps and writes the result as JSON for the Go adapter. Without
--language it detects the language first. With --prefetch it only loads the
models, so their weights are downloaded up front.
"""

import argparse
import gc
import json
import sys

SAMPLE_RATE = 16000


def load_model(name, device):
    from crisperwhisper import CrisperWhisperModel

    if device == "cuda":
        return CrisperWhisperModel(name, backend="ct2")
    # float16 is slow or unsupported on CPUs.
    return CrisperWhisperModel(name, backend="transformers", device="cpu", compute_type="float32")


def load_detector(name):
    # CrisperWhisper can't detect the language, but it is a Whisper fine-tune
    # whose checkpoint still predicts language tokens, so we ask it directly
    # through transformers, the way Whisper does.
    import torch
    from crisperwhisper.model import resolve_model_id
    from transformers import WhisperFeatureExtractor, WhisperForConditionalGeneration, WhisperTokenizer

    repo = resolve_model_id(name)
    if torch.cuda.is_available():
        device, dtype = "cuda", torch.float16
    else:
        device, dtype = "cpu", torch.float32
    model = WhisperForConditionalGeneration.from_pretrained(repo, torch_dtype=dtype).to(device).eval()
    return WhisperFeatureExtractor.from_pretrained(repo), WhisperTokenizer.from_pretrained(repo), model


def free_detector(model):
    # PyTorch keeps freed GPU memory reserved; release it so the transcription
    # model, which doesn't allocate through PyTorch, can use it.
    import torch

    del model
    gc.collect()
    if torch.cuda.is_available():
        torch.cuda.empty_cache()


def detect_language(name, audio_path):
    import torch
    from crisperwhisper.audio import load_audio

    features_extractor, tokenizer, model = load_detector(name)
    # Whisper detects the language from the first 30 seconds.
    audio = load_audio(audio_path)[: SAMPLE_RATE * 30]
    features = features_extractor(audio, sampling_rate=SAMPLE_RATE, return_tensors="pt").input_features
    with torch.no_grad():
        token = model.detect_language(features.to(model.device, model.dtype))
    language = tokenizer.decode(token[0]).strip("<|>")

    free_detector(model)
    return language


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--model", required=True)
    parser.add_argument("--device", default="cpu", choices=["cpu", "cuda"])
    parser.add_argument("--prefetch", action="store_true")
    parser.add_argument("--audio")
    parser.add_argument("--output")
    parser.add_argument("--language")
    args = parser.parse_args()

    if args.prefetch:
        free_detector(load_detector(args.model)[2])
        load_model(args.model, args.device)
        return 0

    language = args.language or detect_language(args.model, args.audio)
    model = load_model(args.model, args.device)
    result = model.transcribe(args.audio, language=language, mode="verbatim", word_timestamps=True)
    payload = {
        "duration": result.duration,
        "words": [{"word": w.word, "start": w.start, "end": w.end} for w in (result.words or [])],
    }
    with open(args.output, "w", encoding="utf-8") as output:
        json.dump(payload, output, ensure_ascii=False)
    return 0


if __name__ == "__main__":
    sys.exit(main())
