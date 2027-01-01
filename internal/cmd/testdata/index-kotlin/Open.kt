package demo.partial

class Known {
  fun kept(): Int = 1
}

class Truncated {
  fun inside(): Int {
    return 2
  }
