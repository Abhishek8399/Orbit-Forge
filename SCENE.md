# Orbit Forge scene format

A UTF-8 JSON file describes a shot. The program accepts data and local OBJ geometry. Scene files cannot run scripts. Every object lives in the coordinates of its parent. Y is up. +Z faces the viewer in the default setup. Angles are degrees. Time is seconds. Unrecognized field names are errors.

## A small vertical short

```json
{
  "width": 540, "height": 960, "seconds": 4, "fps": 24,
  "camera": {"pos": [0,1.85,8], "target": [0,1.52,0], "fov": 40},
  "objects": [
    {"shape":"stage","scale":[0.67,1,0.67]},
    {"shape":"robot","mat":"teal","action":"idle","face":"sleepy",
     "cues":[{"t":0.5,"action":"wave","face":"happy"},{"t":2.8,"action":"nod","face":"surprised"}]}
  ]
}
```

Run `orbitforge check shot.json` before a long render. The summary counts visible geometry instances including prefab parts. Triangles count repeated mesh instances too. The ray tracer intersects spheres analytically. A GLB uses tessellated spheres.

## Scene fields

| Field | Meaning |
| --- | --- |
| width, height | Default 960 × 540. Override the render with `-size 1920x1080`. Use even dimensions for H.264. |
| seconds, fps | Default 4 seconds and 24 frames/s. Clip range 0 to 24 hours exclusive of zero, 1–240 fps. The actual video encoder may support a smaller range. |
| detail | Radial subdivisions for generated curves and exported spheres. Default 48, range 12–256. This changes geometry. Use AA separately for image edges. |
| objects | Nonempty list of shapes or nested groups. |
| materials | Named paints. Replace a palette name to restyle multiple parts at once. |
| camera | Position, look target, lens and movement. |
| sky | Environment and key light. |

## Modeling

Common object fields include an optional unique **id**, **shape**, **mat**, **pos**, **rot**, **scale**, **spin**, **keys**, **array** and **children**. Position, rotation and scale take three numbers. The transform applies positive local scale, X then Y then Z rotation and finally translation. A child inherits the transformed parent space. Group an offset child under a rotating parent for a hinge or orbit.

| Shape | Parameters and dimensions before scaling |
| --- | --- |
| group | Empty pivot. Put objects in children. |
| sphere | Diameter 1. Nonuniform scale makes an ellipsoid. |
| box | Unit cube. Optional bevel, for example 0.12, from zero up to but excluding 0.5. |
| cylinder, cone | Centered on Y, height 1, diameter 1. A cone tip points toward +Y. |
| torus | Lies in XZ with major radius 0.5. The optional radius controls tube thickness, default 0.055. |
| lathe | Spin a profile of [radius,y] pairs around Y. Order the outer wall bottom to top. Start or end on the axis for a closed end. Shallow turns share normals and hard changes retain creases. |
| tube | Path of at least two distinct XYZ points and a positive radius. Open ends. Use spheres at either end for rounded caps. Sample curved paths with additional points. |
| obj | Put a regular file beside the scene and use `"file":"fin.obj"`. Supports vertices, optional vertex normals, negative indices and convex polygon fans. Triangulate concave geometry first. Assign mat in JSON. Material libraries, UV textures and file paths outside the scene folder are ignored or rejected. |
| robot | Articulated character, approximately 3.2 units tall. Named mat changes the coat. Add action, face and cues. |
| planet, stage | Animated ringed planet and circular pedestal. Stage surface is at Y=0. |

Example of an assembly with a repeated detail and a shared pivot

```json
{
  "camera":{"pos":[3,2,5],"target":[0,0.5,0]},
  "objects":[{
    "shape":"group","spin":[0,45,0],
    "children":[
      {"shape":"lathe","mat":"teal","profile":[[0,0],[0.8,0],[0.9,0.22],[0.45,1],[0,1]]},
      {"shape":"sphere","mat":"brass","pos":[0,0.25,0.9],"scale":[0.08,0.08,0.08],
       "array":{"count":20,"turn":[0,18,0]}},
      {"shape":"tube","radius":0.03,"mat":"aqua","path":[[-0.4,1,0],[0,1.34,0],[0.4,1,0]]}
    ]
  }]
}
```

For a row of copies, set `"array":{"count":5,"step":[0.5,0,0]}`. Turn and step can be combined. Each copy rotates about its parent origin and is then translated by its step. The first copy is the unmodified prototype. Copies share geometry and animation.

## Motion and expressions

Keys are ordered by increasing **t**. Start with the base transform at t=0. A key at zero overrides it. An omitted channel holds its last keyed value. Each arriving key accepts **ease** of smooth (default), linear or cut. A cut holds the previous pose until that key. Rotation tracks interpolate the supplied degrees. Key 350 then 370 for a short move across zero. Spin adds degrees per second continuously.

```json
{
  "objects":[
    {"id":"actor","shape":"robot","action":"walk","face":"happy",
     "pos":[-1.2,0,0],
     "keys":[{"t":2.1,"pos":[0,0,0],"ease":"linear"},{"t":3.5,"rot":[0,25,0]}],
     "cues":[{"t":2,"action":"wave"},{"t":3.2,"face":"surprised","action":"point"}]}
  ]
}
```

Actions are **idle, wave, point, nod, walk, dance, jump**. Expressions are **happy, focused, sleepy, surprised, sad, talk**. A cue blends into its new performance over 0.24 seconds. A walk cycles in place. Use position keys for travel. Talking animates the mouth procedurally. It does not synthesize or align recorded speech. Custom actors can be constructed from groups with keyed pivots. Built-in performance cues belong to the robot.

## Camera, lighting and paints

The camera defaults to pos [2,2.1,7.4], target [0,1.35,0] and vertical fov 31 degrees. Camera keys accept pos, target and fov. Use a cut for a new angle, a changing position for a dolly, changing fov for a zoom or **orbit** in degrees per second around the tracked target. A full turn in four seconds uses [0,90,0]. Set **aperture** to a small world-space lens radius and **focus** to an axial distance. Focus defaults to the target distance. **Shutter** is exposure time in seconds, centered on the render time and clamped to the shot. Lens blur, shutter blur and soft-shadow sampling need `-aa 2` or higher. Sampling more finely reduces grain.

```json
{
  "materials":{"jade":{"color":"#11a793","metal":0.51,"rough":0.26,"glow":0}},
  "sky":{"top":"#101530","bottom":"#325573","stars":true,"haze":0.01,
         "key":{"dir":[-3,5,4],"power":1.3,"color":"#ffe8cf","soft":0.06}},
  "objects":[{"shape":"sphere","mat":"jade","pos":[0,1.35,0],"scale":[2,2,2]}]
}
```

Key direction points toward the source. Use nonnegative power, haze and softness. A material can be a named finish or a #RRGGBB color. For the robot coat use a name. Metal and rough range from zero to one. Glow adds self-emission up to 100. It does not light nearby objects. Default named finishes are amber, coral, porcelain, graphite, rubber, glass, brass, steel, aqua, lamp, teal, slate, ink and snow. Glass is a polished opaque visor finish.

## Output and limits

- Use **render** for PNG, MP4 and .frames directories. Use **model** for GLB. Put flags after the input path. Output names must be fresh.
- **-at** selects a single still or static model. **-from** includes a start time. **-to** excludes the end of a clip. **-sheet N** samples the midpoint of each equal time interval into a contact sheet. A sheet uses the requested resolution per panel.
- **-pass beauty** renders the lit image. **cutout** removes the sky and preserves anti-aliased object edges. **mask** gives white coverage on black. **normal** maps world XYZ from −1..1 to RGB. **depth** maps focus divided by focus plus hit distance into an 8-bit grayscale image, with black background. Auxiliary passes are PNG or .frames outputs. For a sticker, omit the ground and other objects too.
- **-aa N** traces an N × N subpixel grid, N from 1–16. **-bounces N** ranges from 0–8. The default is one reflection. **-ao=false** disables screen-space contact shading. **-workers N** selects render concurrency. Zero uses the Go runtime's available processors.
- Animated GLB records the evaluated hierarchy at the requested FPS. The file shares vertex buffers and omits fixed channels. Use **-static -at 0.5** for a posed frame. GLB interpolation is linear between samples. Use a high sample rate for fast action. The native camera FOV at the first frame becomes the fixed exported FOV.
- Input limits include 16 MiB of JSON, 64 MiB per OBJ, one million triangles per OBJ and 32 hierarchy levels. Frame limits are 32,768 pixels per side and 135 million pixels total. These are validation ceilings. Choose smaller settings according to available memory.
- When a shot fails, read the first error on stderr. Check missing companion OBJ files, malformed vectors, camera and target overlap, invalid times, existing output names or the installed Windows encoder. Reduce resolution for a preview. Use frame sequences to isolate video encoding from rendering.
