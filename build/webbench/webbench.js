export default {
  name: 'webbench',
  overlay: true,
  inputs: [{ key: 'length', type: 'int', default: 20, min: 1 }],
  outputs: [{ key: 'value', color: '#ff9800' }],
  calc(bars, p, ta) {
    return { value: ta.sma(ta.source(bars, 'close'), p.length) };
  },
};
