from rest_framework.decorators import api_view
from .serializers import OrderCreateSerializer


@api_view(['POST'])
def create_order(request):
    ser = OrderCreateSerializer(data=request.data)
    ser.is_valid(raise_exception=True)
    return None
