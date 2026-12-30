"""Headless OpenGL worker. Assets and render commands arrive only over stdin."""
import json
import sys

import moderngl as gl
import numpy as np

src, dst = sys.stdin.buffer, sys.stdout.buffer
ctx = gl.create_standalone_context(require=330)
print(json.dumps({"renderer": ctx.info["GL_RENDERER"], "version": ctx.version_code}), flush=True)
width, height = map(int, src.readline().split())
ctx.enable(gl.DEPTH_TEST)
target = ctx.simple_framebuffer((width, height), components=4, samples=min(ctx.max_samples, 4))
resolve = ctx.simple_framebuffer((width, height), components=4)
shadow = ctx.depth_texture((2048, 2048))
shadow.repeat_x = shadow.repeat_y = False
shadow.compare_func = "<="
shadow_map = ctx.framebuffer(depth_attachment=shadow)

vert = """
#version 330
in vec3 point, normal;
in mat4 model;
in vec4 color, finish;
uniform mat4 camera, light;
out vec3 worldPos, worldNormal, base;
out vec4 lightPos;
out vec3 props;
void main(){
    vec4 w=model*vec4(point,1.0);
    gl_Position=camera*w;
    worldNormal=transpose(inverse(mat3(model)))*normal;
    worldPos=w.xyz;
    base=color.rgb;
    props=finish.xyz;
    lightPos=light*w;
}
"""
frag = """
#version 330
in vec3 worldPos, worldNormal, base, props;
in vec4 lightPos;
uniform vec3 eye, sun, power, bottom, top;
uniform float haze;
uniform sampler2DShadow depthMap;
out vec4 result;
void main(){
    vec3 n=normalize(worldNormal), v=normalize(eye-worldPos);
    float diffuse=max(0.0, dot(n,sun));
    vec3 p=lightPos.xyz*0.5+0.5;
    float visibility=1.;
    if(all(greaterThan(p,vec3(0))) && all(lessThan(p,vec3(1)))){
        visibility=0.;
        float bias=0.00028+0.0009*(1.-diffuse);
        for(int i=-1;i<=1;i++) for(int j=-1;j<=1;j++){
            visibility+=texture(depthMap,vec3(p.xy+vec2(i,j)/2048.,p.z-bias))/9.;
        }
    }
    float rough=props.x, metal=props.y;
    vec3 ambient=mix(vec3(.21,.16,.15),vec3(.51,.61,.76),n.y*.5+.5);
    float fill=max(dot(n,normalize(vec3(.73,.29,.62))),0.);
    ambient+=vec3(.15,.19,.24)*fill;
    vec3 h=normalize(sun+v);
    float spec=pow(max(0.,dot(n,h)),mix(156.,6.,rough*rough));
    float rim=pow(1.-max(0.,dot(n,v)),3.)*max(0.,dot(n,normalize(vec3(.4,.6,-.7))));
    vec3 c=base*(ambient+power*diffuse*visibility*.79)*(1.-.48*metal);
    c+=power*visibility*spec*mix(vec3(.113),base,metal)*(1.-rough*.78);
    c+=vec3(.43,.64,.89)*rim*.76 + base*props.z;
    c+=mix(bottom,top,reflect(-v,n).y*.5+.5)*metal*.45*base;
    c=mix(c,bottom,1.-exp(-haze*distance(eye,worldPos)));
    vec3 excess=max(c-.69,vec3(0.));
    c=min(c,vec3(.69))+.31*(1.-1./(1.+excess/.31));
    vec3 rgb=pow(max(c,vec3(0.)),vec3(1./2.2));
    float luma=dot(rgb,vec3(.2126,.7152,.0722));
    rgb=mix(vec3(luma),rgb,1.09);
    result=vec4(clamp((rgb-.45)*1.055+.45,0.,1.),1.);
}
"""
main = ctx.program(vertex_shader=vert, fragment_shader=frag)
depth = ctx.program(vertex_shader="""
#version 330
in vec3 point;
in mat4 model;
uniform mat4 light;
void main(){gl_Position=light*model*vec4(point,1.);}
""", fragment_shader="#version 330\nvoid main(){}")
sky = ctx.program(vertex_shader="""
#version 330
out vec2 uv;
void main(){
    uv=vec2((gl_VertexID<<1)&2,gl_VertexID&2);
    gl_Position=vec4(uv*2.-1.,.999999,1.);
}
""",fragment_shader="""
#version 330
in vec2 uv;
uniform vec3 bottom, top, forward, right, up;
out vec4 result;
void main(){
    vec3 d=normalize(forward+right*(uv.x-.5)+up*(uv.y-.5));
    vec3 c=mix(bottom,top,smoothstep(-.38,.16,d.y));
    result=vec4(pow(c,vec3(1./2.2)),1.);
}
""")
backdrop = ctx.vertex_array(sky, [])
meshes = {}


def load(data):
    key, vertices, indices = data
    vbo = ctx.buffer(np.asarray(vertices, dtype="f4").tobytes())
    ibo = ctx.buffer(np.asarray(indices, dtype="u4").tobytes())
    inst = ctx.buffer(reserve=96, dynamic=True)
    shaded = ctx.vertex_array(main, [(vbo, "3f 3f", "point", "normal"),
        (inst, "16f 4f 4f /i", "model", "color", "finish")], ibo)
    zpass = ctx.vertex_array(depth, [(vbo, "3f 12x", "point"), (inst, "16f 32x /i", "model")], ibo)
    meshes[key] = inst, shaded, zpass, vbo, ibo


def matrix(program, key, rows):
    program[key].write(np.asarray(rows, dtype="f4").T.copy().tobytes())


def draw(frame):
    for data in frame.get("new") or []:
        load(data)
    eye, forward, right, up, sun, power, top, bottom = np.array(frame["vectors"])
    spread, focus, haze = frame["settings"]
    center = eye + forward * focus
    axis = np.cross(sun, (0, 1, 0) if abs(sun[1]) < .98 else (1, 0, 0))
    axis /= np.linalg.norm(axis)
    radius = max(4.0, focus * spread * max(width, height) * .85)
    # Quantize the lateral light origin to a texel to reduce camera shimmer.
    light = np.array([axis/radius, np.cross(axis, sun)/radius, -sun/45])
    offset = -light @ center
    offset[:2] = np.round(offset[:2]*1024)/1024
    light = np.vstack((np.column_stack((light, offset)), [0, 0, 0, 1]))
    matrix(main, "light", light)
    matrix(depth, "light", light)
    view = np.array([right*2/(width*spread), up*2/(height*spread), forward*1.00004, forward])
    shift = -view @ eye
    shift[2] -= .04
    matrix(main, "camera", np.column_stack((view, shift)))
    for name, value in (("eye",eye),("sun",sun),("power",power),("top",top),("bottom",bottom)):
        main[name].value = tuple(value)
    main["haze"].value = haze
    for name, value in (("forward",forward),("right",right*width*spread),("up",up*height*spread),
                        ("top",top),("bottom",bottom)):
        sky[name].value = tuple(value)
    batches = []
    for key, instances in frame["batches"].items():
        inst, shaded, zpass, _, _ = meshes[int(key)]
        data = np.asarray(instances, dtype="f4").tobytes()
        if inst.size < len(data):
            inst.orphan(len(data))
        inst.write(data)
        batches.append((shaded, zpass, len(data)//96))
    shadow_map.use()
    shadow_map.clear(depth=1.)
    for _, zpass, count in batches:
        zpass.render(instances=count)
    target.use()
    target.clear(0., 0., 0., 1., depth=1.)
    backdrop.render(vertices=3)
    shadow.use(location=0)
    for shaded, _, count in batches:
        shaded.render(instances=count)
    ctx.copy_framebuffer(resolve, target)
    rgba = resolve.read(components=4, alignment=1)
    dst.write(np.frombuffer(rgba, "u1").reshape(height, width, 4)[::-1].tobytes())
    dst.flush()


for packet in src:
    if packet == b"clear\n":
        for buffers in meshes.values():
            for buffer in buffers:
                buffer.release()
        meshes.clear()
    else:
        draw(json.loads(packet))
