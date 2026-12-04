import { useLaunch } from "@tarojs/taro";
import { PropsWithChildren } from "react";

import "./app.css";

const App = ({ children }: PropsWithChildren) => {
  useLaunch(() => {
    console.log("App launched.");
  });

  return children;
};

export default App;
