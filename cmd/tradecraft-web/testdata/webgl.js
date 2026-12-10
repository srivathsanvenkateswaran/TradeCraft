// As much of WebGL 2 as Gio's renderer asks for before and while it draws, for upload_test.go. It draws nothing.
// The value of this script is the context, with two counts: uploads is how many calls had bytes, and buffers
// how many ArrayBuffers were made since the script ran.
(() => {
  const g = globalThis;
  const real = g.ArrayBuffer;
  const gl = { uploads: 0, buffers: 0 };
  g.ArrayBuffer = class extends real { constructor(n) { super(n); gl.buffers++; } };
  g.WebGL2RenderingContext = class {};
  Object.setPrototypeOf(gl, g.WebGL2RenderingContext.prototype);
  const parameters = {
    0x1f02: "WebGL 2.0", 0x0d33: 8192, // VERSION, MAX_TEXTURE_SIZE
    0x0c22: [0, 0, 0, 0], 0x0ba2: [0, 0, 0, 0], // COLOR_CLEAR_VALUE, VIEWPORT
    0x84e0: 0x84c0, // ACTIVE_TEXTURE: TEXTURE0
  };
  const answers = {
    getParameter: (name) => parameters[name] ?? null,
    getSupportedExtensions: () => [],
    getExtension: () => ({}),
    checkFramebufferStatus: () => 0x8cd5, // FRAMEBUFFER_COMPLETE
    getFramebufferAttachmentParameter: () => 0x8c40, // SRGB
    getProgramParameter: () => true,
    getShaderParameter: () => true,
    getVertexAttrib: () => 0,
    getVertexAttribOffset: () => 0,
    bufferData(_, data) { if (real.isView(data)) gl.uploads++; },
  };
  for (const name of ["Buffer", "Framebuffer", "Program", "Shader", "Texture"]) answers["create" + name] = () => ({});
  const context = new Proxy(gl, { get: (t, name) => t[name] ?? answers[name] ?? (name === "then" ? undefined : () => null) });
  return { context, close() { g.ArrayBuffer = real; delete g.WebGL2RenderingContext; } };
})()
