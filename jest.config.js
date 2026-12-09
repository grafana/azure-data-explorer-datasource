// force timezone to UTC to allow tests to work regardless of local timezone
// generally used by snapshots, but can affect specific tests
process.env.TZ = 'UTC';

const { grafanaESModules, nodeModulesToTransform } = require('./.config/jest/utils');
const baseConfig = require('./.config/jest.config');

// Jest configuration provided by Grafana scaffolding
module.exports = {
  ...baseConfig,
  // d3-color and d3-interpolate now ship .mjs files. The scaffolded transform only matches
  // .js/.ts, so Jest loads them as CommonJS and fails on `export`. Remove this once .config
  // is on a create-plugin version that includes grafana/plugin-tools#3051.
  transform: {
    ...baseConfig.transform,
    '^.+\\.mjs$': baseConfig.transform['^.+\\.(t|j)sx?$'],
  },
  // @grafana/llm v1+ pulls in @modelcontextprotocol/sdk and pkce-challenge which ship
  // ESM-only browser builds. Force Node.js export conditions so the CJS builds are used.
  testEnvironmentOptions: {
    customExportConditions: ['node', 'require', 'default'],
  },
  transformIgnorePatterns: [
    nodeModulesToTransform([...grafanaESModules, '@modelcontextprotocol', '@marcbachmann/cel-js']),
  ],
};
