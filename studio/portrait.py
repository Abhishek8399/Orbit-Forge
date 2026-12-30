"""Assemble a CC0 portrait GLB and an original high-collar costume.
Run with Python 3.10+ from the repository root. No third-party Python packages.
"""
import hashlib
import json
import math
from pathlib import Path
import struct
import urllib.request

SOURCE = "https://raw.githubusercontent.com/ibrews/VitruvianGodot/2465c56979d6d6bcd172c9f08ab1cf016c7f6714/godot_project/"
FILES = {
    "vitruvian_head.glb": "54efb42e9f3dd7e7cf3c3e86ed5298f3ba26e341d5743245cbe2621c547c5f1f",
    "vitruvian_hair.glb": "56cdb420d44f343f2e338630a78722ab1f9629e722b48da4af9b6412b5e77eba",
    "vit_face_bc.png": "7f5314694e267a7fb7270eab6159bb4a988220e13060cfabd7194df14a164a6d",
    "vit_face_n.png": "4223812ccc96211f6aa3ad61da314d2295ee459e4751081c9e35a45b0c0fd6b3",
    "vit_face_rough.png": "f9911cd24f8aa5c81a3fd32ac977d45b36bcf2f7404b11749aca1024fca41400",
    "vit_mouth.png": "2e4d0f7e5a2f28613ed54bbd07fa2300b62a6c2b98dc7c1f6f0ac5ce5fe8da64",
    "vit_iris.png": "e46a988b904b49db6343457215353a309dc67c19e03a6d02e00dea8fb5c51e49",
    "vit_sclera.png": "72bcb85327cf67ef0b0b35a8b6822293bc2059f9f11314a9aebffc95f31e08a7",
    "vit_hair_diffuse.png": "65e2708cf53024080d5b3a53f42509bdeed2df936272e48f068f2a06467cd352",
    "vit_hair_opacity.png": "fb4ecd24ab071ea777584466daed0be8103a4ddee392150d070b86819d336123",
}
cache = Path("out/face-src")
cache.mkdir(exist_ok=True, parents=True)


def read(name):
    path = cache / name
    data = path.read_bytes() if path.is_file() else urllib.request.urlopen(SOURCE + name, timeout=90).read()
    if hashlib.sha256(data).hexdigest() != FILES[name]:
        raise ValueError("Upstream digest mismatch for " + name)
    if not path.exists():
        path.write_bytes(data)
    return data


def unpack(name):
    src = read(name)
    n = struct.unpack_from("<I", src, 12)[0]
    doc = json.loads(src[20:20+n])
    return doc, bytearray(src[28+n:])


doc, binary = unpack("vitruvian_head.glb")
hair, hairbin = unpack("vitruvian_hair.glb")
for accessor in hair["accessors"]:
    accessor["bufferView"] += len(doc["bufferViews"])
for view in hair["bufferViews"]:
    view["byteOffset"] = view.get("byteOffset", 0) + len(binary)
for mesh in hair["meshes"]:
    for prim in mesh["primitives"]:
        prim["attributes"] = {k: v+len(doc["accessors"]) for k, v in prim["attributes"].items()}
        prim["indices"] += len(doc["accessors"])
        prim["material"] += len(doc["materials"])
for node in hair["nodes"]:
    node["mesh"] += len(doc["meshes"])
for k in ["nodes", "accessors", "bufferViews", "meshes", "materials"]:
    doc[k].extend(hair[k])
binary.extend(hairbin)
doc["scenes"][0]["nodes"] = list(range(len(doc["nodes"])))
doc["images"], doc["textures"] = [], []


def buffer(data):
    idx = len(doc["bufferViews"])
    doc["bufferViews"].append({"buffer": 0, "byteOffset": len(binary), "byteLength": len(data)})
    binary.extend(data)
    binary.extend(b"\0" * (-len(binary) % 4))
    return idx


def texture(name):
    idx = len(doc["images"])
    doc["images"].append({"bufferView": buffer(read("vit_"+name+".png")), "mimeType": "image/png"})
    doc["textures"].append({"source": idx})
    return {"index": idx}


tex = {key: texture(key) for key in ("face_bc", "face_n", "face_rough", "iris", "mouth", "sclera", "hair_diffuse", "hair_opacity")}
for mesh in doc["meshes"]:
    for p in mesh["primitives"]:
        p["attributes"] = {k:v for k,v in p["attributes"].items() if k in ("POSITION", "NORMAL", "TEXCOORD_0", "TANGENT")}
for mat in doc["materials"]:
    name = mat["name"].split(".")[0]
    pbr = {"metallicFactor": 0, "roughnessFactor": .52}
    mat["pbrMetallicRoughness"] = pbr
    if name == "VitSkin":
        pbr.update(baseColorTexture=tex["face_bc"], metallicRoughnessTexture=tex["face_rough"], roughnessFactor=.83)
        mat["normalTexture"] = dict(tex["face_n"], scale=.53)
    if name == "VitIris":
        pbr.update(baseColorTexture=tex["iris"], roughnessFactor=.28)
    if name == "VitSclera":
        pbr.update(baseColorTexture=tex["sclera"], roughnessFactor=.26)
    if name == "VitMouth":
        pbr.update(baseColorTexture=tex["mouth"])
    if name == "VitCaruncle":
        pbr["baseColorFactor"] = [.52, .178, .12, 1]
    if name in ("VitTearline", "VitCornea2", "VitEyeshadow"):
        mat["alphaMode"] = "BLEND"
        pbr.update(baseColorFactor=[.18, .1, .09, .055], roughnessFactor=.095)
    if name in ("VitHairMat", "VitBrowCardsMat"):
        pbr.update(baseColorTexture=tex["hair_diffuse"], baseColorFactor=[.32,.21,.16,1],roughnessFactor=.56)
        # The editor binds this linear grayscale texture as the alpha map.
        mat["occlusionTexture"] = dict(tex["hair_opacity"],strength=0)
        mat["extras"] = {"orbitHair": True}


def accessor(values, n, index=False):
    size = len(values)//n
    obj = {"bufferView":buffer(struct.pack("<"+str(len(values))+("I" if index else "f"),*values)),
           "type":"SCALAR" if index else "VEC3","componentType":5125 if index else 5126,"count":size}
    if not index:
        obj.update(min=[min(values[i::3]) for i in range(3)],max=[max(values[i::3]) for i in range(3)])
    doc["accessors"].append(obj)
    return len(doc["accessors"])-1


# Tailored shoulder silhouette and a ribbed turtleneck. Coordinates are in metres.
rows=[(1.318,.218,.125),(1.36,.217,.122),(1.407,.20,.108),(1.44,.159,.098),
      (1.46,.103,.083),(1.47,.071,.073),(1.5,.068,.067),(1.53,.064,.067),
      (1.532,.062,.066),(1.53,.052,.055)]
verts, normals, faces = [], [], []
for j,(height,rx,rz) in enumerate(rows):
    for i in range(128):
        angle=2*math.pi*i/128
        x,z=math.cos(angle),math.sin(angle)
        delta=.0007*math.cos(64*angle)
        verts.extend([x*(rx+delta),height,z*(rz+delta)-.032])
        lo,hi=rows[max(0,j-1)],rows[min(len(rows)-1,j+1)]
        normal=[x*(hi[0]-lo[0]),(lo[1]-hi[1])*x*x+(lo[2]-hi[2])*z*z,z*(hi[0]-lo[0])]
        normals.extend(v/math.hypot(*normal) for v in normal)
        if j:
            a=(j-1)*128+i
            b=(j-1)*128+(i+1)%128
            faces.extend([a,a+128,b,b,a+128,b+128])
mat=len(doc["materials"])
doc["materials"].append({"name":"WovenIndigo","doubleSided":True,"pbrMetallicRoughness":{"baseColorFactor":[.032,.067,.122,1],"metallicFactor":0,"roughnessFactor":.84}})
doc["nodes"].append({"mesh":len(doc["meshes"]),"name":"Indigo high collar"})
doc["scenes"][0]["nodes"].append(len(doc["nodes"])-1)
doc["meshes"].append({"name":"Knitwear","primitives":[{"attributes":{"POSITION":accessor(verts,3),"NORMAL":accessor(normals,3)},"indices":accessor(faces,1,True),"material":mat}]})
doc["buffers"][0]["byteLength"]=len(binary)
doc["asset"]["copyright"]="CC0 Vitruvian head and textures by the CharMorph contributors, adapted for Orbit Forge."
doc["asset"]["generator"]="Orbit Forge Portrait"
text=json.dumps(doc,separators=(",",":")).encode()
text+=b" "*(-len(text)%4)
dest=Path("out/portrait.glb")
with dest.open("xb") as out:
    out.write(struct.pack("<5I",0x46546c67,2,28+len(binary)+len(text),len(text),0x4e4f534a))
    out.write(text)
    out.write(struct.pack("<II",len(binary),0x004e4942))
    out.write(binary)
print(dest, dest.stat().st_size)
