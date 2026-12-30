"""Create a blind listening sheet and optional batch of offline voice auditions."""
import argparse
import csv
import json
from pathlib import Path
import random
import subprocess

PHRASES = [
    ("neutral", "आज की कहानी यहीं से शुरू होती है।", "Our story starts here."),
    ("warm", "अरे, तुम आ गए! अंदर आओ।", "You made it. Come on in."),
    ("sad", "मुझे लगा था, वो आज लौट आएगी।", "I thought she would come back today."),
    ("urgent", "जल्दी करो, बस निकलने वाली है!", "Hurry, the bus is leaving!"),
    ("curious", "दरवाज़े के पीछे कौन है?", "Who is behind that door?"),
    ("excited", "देखो, हमारी नाव तैर रही है!", "Look, our boat is floating!"),
    ("calm", "एक पल रुको… फिर धीरे से बोलो।", "Wait a moment… then speak softly."),
    ("neutral", "टिकट ₹1,500 का है।", "The ticket costs fifteen hundred rupees."),
    ("neutral", "ट्रेन 08:15 पर आएगी।", "The train arrives at eight fifteen."),
    ("happy", "namaste दोस्त, आज का plan क्या है?", "Namaste, what is the plan today?"),
]
VOICES = ["hf_alpha", "hf_beta", "hm_omega", "hm_psi", "af_heart", "af_bella",
          "af_sarah", "am_michael", "am_adam", "am_echo", "bf_emma", "bm_george"]


def create(directory, count, engine):
    directory.mkdir(parents=True, exist_ok=False)
    order = [(voice, style, hi if voice.startswith("h") else en)
             for style, hi, en in PHRASES for voice in VOICES][:count]
    random.Random(524).shuffle(order)
    shots = []
    with (directory/"score.csv").open("x", newline="", encoding="utf-8-sig") as score, (directory/"key.csv").open("x", newline="", encoding="utf-8-sig") as key:
        scores, keys = csv.writer(score), csv.writer(key)
        scores.writerow(["ID", "Intended words", "Pronunciation 1-5", "Naturalness 1-5", "Emotion heard", "Unclear word", "Notes"])
        keys.writerow(["ID", "Voice", "Requested delivery"])
        for i, (voice, mood, text) in enumerate(order, start=1):
            name = f"T{i:03d}"
            scores.writerow([name, text, "", "", "", "", ""])
            keys.writerow([name, voice, mood])
            shots.append({"id": name, "objects": [{"shape":"sphere"}], "dialogue": [
                {"speaker":"reader", "voice":voice, "text":text, "emotion":mood, "pause":.4}
            ]})
    project = {"version":2,"title":"Listening evaluation","width":160,"height":90,
               "detail":12,"cast":{"reader":{}},"shots":shots}
    path=directory/"listening.json"
    path.write_text(json.dumps(project,ensure_ascii=False,indent=2),encoding="utf-8")
    if engine:
        subprocess.run([str(Path(engine).resolve()),"film","audio",str(path),"-o",str(directory/"takes")],check=True)
    print(f"Prepared {count} prompts. Scores are intentionally blank until reviewed by a listener.")


if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("output",type=Path)
    parser.add_argument("--engine",type=Path)
    parser.add_argument("--count",type=int,choices=range(1,121),default=120)
    args=parser.parse_args()
    create(args.output,args.count,args.engine)
