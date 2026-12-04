module.exports = {
  presets: [
    [
      "taro",
      {
        compiler: "webpack5",
        framework: "react",
        ts: true,
        useBuiltIns: process.env.TARO_ENV === "h5" ? "usage" : false,
      },
    ],
  ],
};
