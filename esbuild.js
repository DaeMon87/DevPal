const esbuild = require("esbuild");
const { sassPlugin } = require("esbuild-sass-plugin");

esbuild
    .build({
        entryPoints: ["frontend/Application.tsx", "frontend/style.scss"],
        outdir: "public/assets",
        bundle: true,
        minify: true,
        // Code splitting lets each highlight.js language load on demand. It needs ES modules,
        // so views/index.tmpl loads the entry with <script type="module">.
        splitting: true,
        format: "esm",
        chunkNames: "chunks/[name]-[hash]",
        publicPath: "/assets/",
        loader: { ".svg": "file" },
        assetNames: "img/[name]-[hash]",
        plugins: [sassPlugin()],
    })
    .then(() => console.log("⚡ Build complete! ⚡"))
    .catch((err) => {
        console.error(err);
        process.exit(1);
    });
