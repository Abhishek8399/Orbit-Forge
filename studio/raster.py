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
out vec4 props;
void main(){
    vec4 w=model*vec4(point,1.0);
    gl_Position=camera*w;
    worldNormal=transpose(inverse(mat3(model)))*normal;
    worldPos=w.xyz;
    base=color.rgb;
    props=finish;
    lightPos=light*w;
}
"""
frag = """
#version 330
in vec3 worldPos, worldNormal, base;
in vec4 props;
uniform float focusDepth;
in vec4 lightPos;
uniform vec3 eye, sun, power, bottom, top;
uniform float haze;
uniform int lampCount;
uniform vec4 lamps[4];
uniform vec3 radiance[4];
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
    // Diffuse practicals represent pools of bounced light, with no shiny hot spots.
    vec3 nearby=vec3(0.);
    for(int i=0;i<lampCount;i++){
        vec3 delta=lamps[i].xyz-worldPos;
        float d2=dot(delta,delta);
        float facing=clamp(.23+.77*dot(n,delta)*inversesqrt(max(1e-8,d2)),0.,1.);
        nearby+=radiance[i]*facing/(1.+d2*lamps[i].w);
    }
    if(lampCount>0 && props.w<.5){
        // In an enclosed set let the local sources replace the studio rim.
        vec3 room=ambient*vec3(.32,.38,.56);
        c=base*(room+visibility*diffuse*power*.45+props.z);
        c+=spec*power*visibility*(1.-rough)*.066;
        c+=base*(.16*rim+metal*.24);
    }
    c+=base*nearby;
    if(props.w>1.5){
        // Two diffuse paint values, eased at the terminator. The thin, coloured
        // edge is reflected skylight. Only authored eye glints emit light.
        float facing=dot(n,sun);
        float wrapped=clamp((facing+.35)/1.35,0.,1.);
        float lit=smoothstep(.35,.65,wrapped)*(.19+.81*visibility);
        vec3 skyHue=bottom/max(.04,max(max(bottom.r,bottom.g),bottom.b));
        vec3 low=.45*mix(vec3(1.),skyHue,.25)*(.52+.16*n.y);
        vec3 high=low+power*(.37+.32*wrapped);
        vec3 paint=mix(low,high,lit);
        float side=pow(1.-clamp(dot(n,v),0.,1.),2.5);
        float skylight=clamp(dot(n,normalize(vec3(.85,.54,-.62))),0.,1.);
        c=base*(paint+nearby+props.z);
        c+=vec3(.008,.031,.082)*skylight*skylight*max(0.,n.x);
        c+=vec3(.019,.061,.141)*side*skylight*(1.-diffuse);
        c*=1.-.28*smoothstep(.68,.95,side);
    } else if(props.w>.5){
        float edge=1.-clamp(dot(n,v),0.,1.);
        float bounce=max(0.,dot(n,normalize(vec3(.84,.1,-.6))));
        c=mix(c,c*vec3(.76,.84,1.10),.55*(1.-diffuse));
        c+=vec3(.09,.31,.58)*bounce*pow(edge,1.45);
        c*=1.-.63*smoothstep(.79,1.,edge);
    }
    c=mix(c,bottom,1.-exp(-haze*distance(eye,worldPos)));
    vec3 excess=max(c-.69,vec3(0.));
    c=min(c,vec3(.69))+.31*(1.-1./(1.+excess/.31));
    vec3 rgb=pow(max(c,vec3(0.)),vec3(1./2.2));
    float luma=dot(rgb,vec3(.2126,.7152,.0722));
    rgb=mix(vec3(luma),rgb,1.09);
    result=vec4(clamp((rgb-.45)*1.055+.45,0.,1.),clamp(1.-focusDepth*gl_FragCoord.w,0.,1.));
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


# Keep the actor in focus and soften distant lights using the background
# circle of confusion. Alpha is scratch depth only inside the two passes.
full_screen = """
#version 330
out vec2 uv;
void main(){
  uv=vec2((gl_VertexID<<1)&2,gl_VertexID&2);
  gl_Position=vec4(uv*2.-1.,0.,1.);
}
"""
blur = ctx.program(vertex_shader=full_screen, fragment_shader="""
#version 330
in vec2 uv;
out vec4 result;
uniform sampler2D picture, highlights;
uniform vec2 axis;
uniform bool halation;
void main(){
    vec4 pixel=texture(picture,uv);
    float radius=pixel.a*smoothstep(.12,.38,pixel.a);
    vec3 c=pixel.rgb;
    if (radius>.01) {
        float total=1.;
        for(int i=1;i<=9;i++){
            float j=float(i)/9.;
            for(int s=-1;s<=1;s+=2){
                vec4 tap=texture(picture,uv+axis*radius*j*float(s));
                float w=exp(-2.35*j*j)*smoothstep(.10,.48,tap.a);
                c+=w*tap.rgb; total+=w;
            }
        }
        c/=total;
    }
    // Defocused pin lights spread into their surroundings. Exclude the
    // in-focus subject so an eye glint never turns into a glowing patch.
    if (halation && axis.x==0. && pixel.a>.26) {
        c+=(1.-c)*texture(highlights,uv).rgb*1.6*smoothstep(.26,.55,pixel.a);
    }
    result=vec4(c,axis.x==0.?1.:pixel.a);
}
""")
blur_quad = ctx.vertex_array(blur, [])
lens_buffers = []
# A separable, quarter-resolution highlight filter keeps the night sky clean
# without sparse radial samples showing up as rings around distant lights.
halo = ctx.program(vertex_shader=full_screen, fragment_shader="""
#version 330
in vec2 uv;
out vec4 result;
uniform sampler2D source;
uniform vec2 axis;
void main(){
    vec3 glow=vec3(0.);
    float weight=0.;
    for(int i=-12;i<=12;i++){
        float j=float(i)/12.;
        vec4 tap=texture(source,uv+j*axis);
        float w=exp(-3.5*j*j);
        float hot=smoothstep(.47,.86,max(tap.r,max(tap.g,tap.b)))*smoothstep(.17,.62,tap.a);
        glow+=w*tap.rgb*(axis.x!=0.?hot:1.);
        weight+=w;
    }
    result=vec4(glow/weight,1.);
}
""")
halo_quad = ctx.vertex_array(halo, [])
halo_buffers = []
blur['highlights'].value = 1


def defocus(radius, night):
    if not lens_buffers:
        for _ in range(2):
            tex = ctx.texture((width, height), components=4)
            tex.repeat_x = tex.repeat_y = False
            lens_buffers.append(ctx.framebuffer([tex]))
    a, b = lens_buffers
    ctx.copy_framebuffer(a, target)
    ctx.disable(gl.DEPTH_TEST)
    blur['halation'].value = night
    if night:
        if not halo_buffers:
            for _ in range(2):
                tex = ctx.texture((max(1, width//4), max(1, height//4)), components=4)
                tex.repeat_x = tex.repeat_y = False
                halo_buffers.append(ctx.framebuffer([tex]))
        x, y = halo_buffers
        spread = 3.05*radius
        for src_fb, dst_fb, direction in ((a, x, (spread/width, 0)), (x, y, (0, spread/height))):
            dst_fb.use()
            src_fb.color_attachments[0].use(location=0)
            halo["axis"].value = direction
            halo_quad.render(vertices=3)
        y.color_attachments[0].use(location=1)
    for source, output, axis in ((a, b, (radius/width, 0)), (b, resolve, (0, radius/height))):
        output.use()
        source.color_attachments[0].use(location=0)
        blur["axis"].value = axis
        blur_quad.render(vertices=3)
    ctx.enable(gl.DEPTH_TEST)


def draw(frame):
    for data in frame.get("new") or []:
        load(data)
    # Only the deformed position/normal stream changes, shared by both passes.
    for key in frame.get("updates") or []:
        vbo = meshes[key][3]
        data = src.read(vbo.size)
        if len(data) != vbo.size:
            raise EOFError("Incomplete character vertex stream")
        vbo.write(data)
    eye, forward, right, up, sun, power, top, bottom = np.array(frame["vectors"])
    spread, focus, haze, aperture = frame["settings"]
    blur_radius = min(24., aperture / (spread * focus))
    main['focusDepth'].value = focus if blur_radius >= 1. else 0.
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
    lights = frame.get("practicals") or []
    main["lampCount"].value = len(lights)
    if lights:
        slots = np.zeros((4, 4), dtype='f4')
        colors = np.zeros((4, 3), dtype='f4')
        for i, lamp in enumerate(lights):
            slots[i, :3], slots[i, 3], colors[i] = lamp['Pos'], lamp['Radius']**-2, lamp['RGB']
        main["lamps"].write(slots.tobytes())
        main["radiance"].write(colors.tobytes())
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
    if blur_radius >= 1.:
        defocus(blur_radius, bool(lights))
    else:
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
