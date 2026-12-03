import { defineConfig, type UserConfigExport } from '@tarojs/cli'
import path from 'node:path'
import TsconfigPathsPlugin from 'tsconfig-paths-webpack-plugin'
import { type UserDefinedOptions, WeappTailwindcss } from 'weapp-tailwindcss/webpack'

import devConfig from './dev'
import prodConfig from './prod'

const projectRoot = path.resolve(__dirname, '..')

const weappTailwindcssOptions: UserDefinedOptions = {
  appType: 'taro',
  cssEntries: [
    path.resolve(projectRoot, 'src/app.css'),
  ],
  cssOptions: {
    rem2rpx: true,
  },
  tailwindcssBasedir: projectRoot,
}

type MiniWebpackChainFn = NonNullable<
  NonNullable<Extract<UserConfigExport<'webpack5'>, { mini?: unknown }>['mini']>['webpackChain']
>

function configureWebpackChain(chain: Parameters<MiniWebpackChainFn>[0]) {
  chain.resolve.plugin('tsconfig-paths').use(TsconfigPathsPlugin)
  chain.merge({
    plugin: {
      weappTailwindcss: {
        args: [weappTailwindcssOptions],
        plugin: WeappTailwindcss,
      },
    },
  })
}

export default defineConfig<'webpack5'>(async (merge) => {
  const baseConfig: UserConfigExport<'webpack5'> = {
    cache: {
      enable: false
    },
    compiler: 'webpack5',
    copy: {
      options: {
      },
      patterns: [
      ]
    },
    date: '2026-12-3',
    defineConstants: {
    },
    designWidth: 750,
    deviceRatio: {
      375: 2,
      640: 2.34 / 2,
      750: 1,
      828: 1.81 / 2
    },
    framework: 'react',
    h5: {
      miniCssExtractPluginOption: {
        chunkFilename: 'css/[name].[chunkhash].css',
        filename: 'css/[name].[hash].css',
        ignoreOrder: true
      },
      output: {
        chunkFilename: 'js/[name].[chunkhash:8].js',
        filename: 'js/[name].[hash:8].js'
      },
      postcss: {
        autoprefixer: {
          config: {},
          enable: true
        },
        cssModules: {
          config: {
            generateScopedName: '[name]__[local]___[hash:base64:5]',
            namingPattern: 'module'
          },
          enable: false
        }
      },
      publicPath: '/',
      staticDirectory: 'static',
      webpackChain(chain) {
        configureWebpackChain(chain)
      }
    },
    mini: {
      postcss: {
        cssModules: {
          config: {
            generateScopedName: '[name]__[local]___[hash:base64:5]',
            namingPattern: 'module'
          },
          enable: false
        },
        pxtransform: {
          config: {

          },
          enable: true
        }
      },
      webpackChain(chain) {
        configureWebpackChain(chain)
      }
    },
    outputRoot: 'dist',
    plugins: [
      "@tarojs/plugin-generator"
    ],
    projectName: 'pet-feeding-app',
    sourceRoot: 'src',
  }

  process.env.BROWSERSLIST_ENV = process.env.NODE_ENV

  if (process.env.NODE_ENV === 'development') {
    return merge({}, baseConfig, devConfig)
  }
  return merge({}, baseConfig, prodConfig)
})
