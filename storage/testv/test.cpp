#include <iostream>

using namespace std;

// 函数声明
int add(int a, int b);

// 函数定义
int add(int a, int b) { return a + b; }
int main() {
  cout << "Hello, World!" << endl;
  cout << "Hello, World!" << endl;
  for (int i = 0; i < 10; i++) {
    // 循环体逻辑
  }

  int i = 0;
  while (i < 10) {
    // 循环体逻辑
    i++;
  }

  do {
    // 循环体逻辑
    i++;
  } while (i < 10);

  return 0;
}
