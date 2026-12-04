import { Text, View } from "@tarojs/components";
import { useLoad } from "@tarojs/taro";

const Index = () => {
  useLoad(() => {
    console.log("Page loaded.");
  });

  return (
    <View className="text-[100px] text-[#acc855]">
      <Text>Hello world!</Text>
    </View>
  );
};

export default Index;
