from pathlib import Path
import sys
with open(sys.argv[2],"a",encoding="utf8") as f:
    print("\n# App proxy modifications (build 77)\n",file=f)
    print("Source and build scripts: https://github.com/szy914398709-jpg/skydive-ipa-build",file=f)
    print("Xray-core (MPL 2.0), unmodified source: https://github.com/XTLS/Xray-core/tree/b1ed35bdafa1625a8764fe8df95009fc66df0841",file=f)
    print(Path(sys.argv[3],"LICENSE").read_text(),file=f)
    for line in Path(sys.argv[1]).read_text().splitlines():
        if not line or line.startswith("skydive.local/"): continue
        module,version,path=line.split(" ",2)
        print("\n##",module,version,file=f)
        for p in sorted(Path(path).iterdir()):
            if p.is_file() and p.name.lower().startswith(("license","licence","notice","copying")):
                print(p.read_text(errors="replace"),file=f)
