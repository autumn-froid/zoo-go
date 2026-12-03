import { Text, View } from "@tarojs/components";
import { useLoad } from "@tarojs/taro";

const Index = () => {
  useLoad(() => {
    console.log("Page loaded.");
  });

  return (
    <View className='text-[#acc855] text-[100px]'>
      <Text>Hello world!</Text>
    </View>
  );
};

export default Index;
