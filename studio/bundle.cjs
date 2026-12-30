// Rebuild the checked-in offline 3D renderer with the pinned build dependencies.
const path=require('node:path');
const fs=require('node:fs');
const build=path.resolve(__dirname,'../out/editor-build/node_modules');
const esbuild=require(path.join(build,'esbuild'));
const dest=path.resolve(__dirname,'../editor/model.bundle.js');
const license=fs.readFileSync(path.join(build,'three/LICENSE'),'utf8');
esbuild.buildSync({entryPoints:[path.resolve(__dirname,'../editor/model.mjs')],nodePaths:[build],
  format:'iife',globalName:'Orbit3D',bundle:true,minify:true,target:'es2020',legalComments:'inline',
  banner:{js:'/* '+license+' */'},outfile:dest});
const content=fs.readFileSync(dest,'utf8');
if(/<\/script/i.test(content))throw Error('Bundle contains a script terminator.');
